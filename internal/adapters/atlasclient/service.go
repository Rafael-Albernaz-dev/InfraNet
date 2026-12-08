package atlasclient

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"infradesktop/internal/adapters/storage"
	"infradesktop/internal/adapters/vault"
	"infradesktop/internal/modules/access"
	"infradesktop/internal/modules/atlassync"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/foundation"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

type Service struct {
	Store            *storage.Store
	Vault            *vault.Vault
	Client           *Client
	History          *CallHistory
	CollectorVersion string
	CollectorName    string
	Now              func() time.Time
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

func (s *Service) client() *Client {
	if s.Client != nil {
		return s.Client
	}
	return &Client{Now: s.now}
}

func (s *Service) collectorName() string {
	if strings.TrimSpace(s.CollectorName) != "" {
		return strings.TrimSpace(s.CollectorName)
	}
	if h, err := os.Hostname(); err == nil && strings.TrimSpace(h) != "" {
		return strings.TrimSpace(h)
	}
	return "infranet-collector"
}

func (s *Service) companyLabel(ctx context.Context, company string) string {
	st, code := s.Store.Read(ctx)
	if code == access.OK {
		for _, c := range st.Companies {
			if c.ID == company && strings.TrimSpace(c.Name) != "" {
				return strings.TrimSpace(c.Name)
			}
		}
	}
	return company
}

func (s *Service) Link(
	ctx context.Context, company, endpoint, invite string,
) (atlassync.LinkStatus, equipment.Code) {
	return s.LinkAs(ctx, company, endpoint, invite, "")
}

func (s *Service) LinkAs(
	ctx context.Context, company, endpoint, invite, actor string,
) (atlassync.LinkStatus, equipment.Code) {
	base, ok := atlassync.ValidateEndpoint(endpoint)
	if !ok || strings.TrimSpace(invite) == "" {
		return atlassync.LinkStatus{}, equipment.Invalid
	}
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return atlassync.LinkStatus{}, equipment.Unavailable
	}
	defer clear(priv)

	// Decouple enroll from the 3 s IPC deadline so a one-time invite is never burned.
	enrollCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), atlassync.EnrollHTTPBudget)
	defer cancel()

	pubB64 := base64.StdEncoding.EncodeToString(pub)
	proofInput := atlassync.EnrollProofInput(SHA256Hex(invite), pubB64)
	proofB64 := base64.StdEncoding.EncodeToString(ed25519.Sign(priv, proofInput))
	req := EnrollRequest{
		ContractVersion:  atlassync.ContractVersion,
		PublicKey:        pubB64,
		CompanyLabel:     s.companyLabel(enrollCtx, company),
		CollectorName:    s.collectorName(),
		CollectorVersion: s.CollectorVersion,
		Proof:            proofB64,
	}
	resp, status, errCode, err := s.client().Enroll(enrollCtx, base, invite, req)
	if err != nil {
		log.Printf("atlas event=enroll_error company=%s status=%d", company, status)
		if status == 0 {
			return atlassync.LinkStatus{}, atlassync.EnrollUnreachable
		}
		return atlassync.LinkStatus{}, equipment.Unavailable
	}
	if status != http.StatusCreated {
		log.Printf("atlas event=enroll_rejected company=%s status=%d code=%s", company, status, errCode)
		return atlassync.LinkStatus{}, mapEnrollErrorCode(status, errCode)
	}
	// After 201 Created, persistence must never be cancelled by IPC or HTTP deadlines.
	persistCtx := context.WithoutCancel(ctx)
	return s.persistLink(persistCtx, company, base, actor, resp, priv)
}

func (s *Service) persistLink(
	ctx context.Context, company, base, actor string, resp EnrollResponse, priv ed25519.PrivateKey,
) (atlassync.LinkStatus, equipment.Code) {
	if resp.CollectorID == "" || resp.KeyID == "" {
		return atlassync.LinkStatus{}, equipment.Unavailable
	}
	inst, wrapped, code := s.Store.AtlasVaultContext(ctx, company)
	if code != equipment.OK {
		return atlassync.LinkStatus{}, code
	}
	sealed, newWrapped, code := s.Vault.SealAtlasKey(inst, company, resp.KeyID, priv, wrapped)
	if code != equipment.OK {
		return atlassync.LinkStatus{}, code
	}
	var saveWrapped []byte
	if len(wrapped) == 0 {
		saveWrapped = newWrapped
	}
	nowStr := s.now().Format(time.RFC3339)
	rec := atlassync.LinkRecord{
		CollectorID:      resp.CollectorID,
		KeyID:            resp.KeyID,
		AccountName:      resp.AccountName,
		Endpoint:         base,
		SealedPrivateKey: sealed,
		Sequence:         0,
		State:            "VINCULADO",
		LinkedAt:         nowStr,
		LinkedBy:         strings.TrimSpace(actor),
		StateSince:       nowStr,
		LastStatusCode:   http.StatusCreated,
		LastCallAt:       nowStr,
	}
	if code = s.Store.SaveAtlasLink(ctx, company, rec, saveWrapped); code != equipment.OK {
		return atlassync.LinkStatus{}, code
	}
	s.History.Clear(company)
	log.Printf("atlas event=linked company=%s collector_id=%s key_id=%s", company, resp.CollectorID, resp.KeyID)
	return s.Status(ctx, company)
}

func (s *Service) Unlink(ctx context.Context, company string) equipment.Code {
	code := s.Store.DeleteAtlasLink(ctx, company)
	if code == equipment.OK {
		s.History.Clear(company)
		log.Printf("atlas event=unlinked company=%s", company)
	}
	return code
}

func (s *Service) Status(ctx context.Context, company string) (atlassync.LinkStatus, equipment.Code) {
	now := s.now()
	st, code := s.Store.AtlasStatus(ctx, company, now)
	if code != equipment.OK || !st.Linked {
		return st, code
	}
	if s.History != nil {
		st.RecentCalls = s.History.Recent(company)
		st.RecentSessionChanges1m = s.History.RecentSessionChanges1m(company, now)
	}
	return st, equipment.OK
}

func mapEnrollErrorCode(status int, code string) equipment.Code {
	switch status {
	case http.StatusConflict:
		if code == string(atlassync.EnrollCollectorActive) {
			return atlassync.EnrollCollectorActive
		}
		return access.Unavailable
	case http.StatusTooManyRequests:
		return atlassync.EnrollRateLimited
	case http.StatusUnauthorized:
		return access.Unauthorized
	case http.StatusForbidden:
		return equipment.Code(foundation.Denied)
	case http.StatusBadRequest:
		return access.Invalid
	default:
		return access.Unavailable
	}
}
