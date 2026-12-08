package atlasclient

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"infradesktop/internal/modules/atlassync"
	"io"
	"net/http"
	"strings"
	"time"
)

var (
	errInvalidEndpoint = errors.New("atlasclient: endpoint must use https or loopback http")
	errInvalidKey      = errors.New("atlasclient: invalid ed25519 private key")
)

type Client struct {
	HTTP *http.Client
	Now  func() time.Time
}

type EnrollRequest struct {
	ContractVersion  string `json:"contract_version"`
	PublicKey        string `json:"public_key"`
	CompanyLabel     string `json:"company_label"`
	CollectorName    string `json:"collector_name"`
	CollectorVersion string `json:"collector_version"`
	Proof            string `json:"proof"`
}

type EnrollResponse struct {
	CollectorID string `json:"collector_id"`
	KeyID       string `json:"key_id"`
	AccountName string `json:"account_name"`
}

type SyncCallResult struct {
	StatusCode int
	RetryAfter string
	ErrorCode  string
	Response   atlassync.SyncResponse
}

type errorBody struct {
	Error string `json:"error"`
	Path  string `json:"path"`
}

func (c *Client) httpClient() *http.Client {
	if c != nil && c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{Timeout: atlassync.EnrollHTTPBudget}
}

func (c *Client) now() time.Time {
	if c != nil && c.Now != nil {
		return c.Now().UTC()
	}
	return time.Now().UTC()
}

func (c *Client) Enroll(
	ctx context.Context, endpoint, invite string, req EnrollRequest,
) (EnrollResponse, int, string, error) {
	base, ok := atlassync.ValidateEndpoint(endpoint)
	if !ok {
		return EnrollResponse{}, 0, "", errInvalidEndpoint
	}
	raw, err := json.Marshal(req)
	if err != nil {
		return EnrollResponse{}, 0, "", err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/v1/enroll", bytes.NewReader(raw))
	if err != nil {
		return EnrollResponse{}, 0, "", err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+invite)
	resp, err := c.httpClient().Do(httpReq)
	if err != nil {
		return EnrollResponse{}, 0, "", err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if err != nil {
		return EnrollResponse{}, resp.StatusCode, "", err
	}
	if resp.StatusCode != http.StatusCreated {
		var eb errorBody
		// ignored: error body is optional on non-201 responses.
		_ = json.Unmarshal(body, &eb)
		return EnrollResponse{}, resp.StatusCode, eb.Error, nil
	}
	var out EnrollResponse
	if err = json.Unmarshal(body, &out); err != nil {
		return EnrollResponse{}, resp.StatusCode, "", err
	}
	return out, resp.StatusCode, "", nil
}

func (c *Client) Sync(
	ctx context.Context, endpoint, keyID string, privKey []byte, payload atlassync.SyncPayload,
) (SyncCallResult, error) {
	base, ok := atlassync.ValidateEndpoint(endpoint)
	if !ok {
		return SyncCallResult{}, errInvalidEndpoint
	}
	if len(privKey) != ed25519.PrivateKeySize || keyID == "" {
		return SyncCallResult{}, errInvalidKey
	}
	gzBody, err := gzipJSON(payload)
	if err != nil {
		return SyncCallResult{}, err
	}
	httpReq, err := c.buildSignedSyncRequest(ctx, base, keyID, privKey, gzBody)
	if err != nil {
		return SyncCallResult{}, err
	}
	resp, err := c.httpClient().Do(httpReq)
	if err != nil {
		return SyncCallResult{StatusCode: 0}, err
	}
	defer resp.Body.Close()
	return parseSyncHTTPResponse(resp)
}

func (c *Client) buildSignedSyncRequest(
	ctx context.Context, base, keyID string, privKey, gzBody []byte,
) (*http.Request, error) {
	nonce, err := randomNonce()
	if err != nil {
		return nil, err
	}
	ts := c.now().Format(time.RFC3339)
	sum := sha256.Sum256(gzBody)
	contentHash := hex.EncodeToString(sum[:])
	signInput := atlassync.SigningInput(http.MethodPost, "/v1/sync", keyID, ts, nonce, contentHash)
	sig := base64.StdEncoding.EncodeToString(ed25519.Sign(ed25519.PrivateKey(privKey), signInput))

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/v1/sync", bytes.NewReader(gzBody))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Content-Encoding", "gzip")
	httpReq.Header.Set("X-Atlas-Key", keyID)
	httpReq.Header.Set("X-Atlas-Timestamp", ts)
	httpReq.Header.Set("X-Atlas-Nonce", nonce)
	httpReq.Header.Set("X-Atlas-Content-SHA256", contentHash)
	httpReq.Header.Set("X-Atlas-Signature", sig)
	return httpReq, nil
}

func parseSyncHTTPResponse(resp *http.Response) (SyncCallResult, error) {
	res := SyncCallResult{
		StatusCode: resp.StatusCode,
		RetryAfter: strings.TrimSpace(resp.Header.Get("Retry-After")),
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
	if err != nil {
		return res, err
	}
	if resp.StatusCode == http.StatusOK {
		if len(body) > 0 {
			if err = json.Unmarshal(body, &res.Response); err != nil {
				return res, err
			}
		}
		return res, nil
	}
	var eb errorBody
	// ignored: error body is optional on non-200 responses.
	_ = json.Unmarshal(body, &eb)
	res.ErrorCode = eb.Error
	return res, nil
}

func gzipJSON(v any) ([]byte, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	// ignored: only the write error is relevant when gzipping JSON.
	if _, err = gz.Write(raw); err != nil {
		_ = gz.Close() // ignored: write error takes precedence.
		return nil, err
	}
	if err = gz.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func randomNonce() (string, error) {
	b := make([]byte, 16)
	// ignored: io.ReadFull only needs its error check here.
	if _, err := io.ReadFull(rand.Reader, b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func SHA256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}
