// Package atlasserver implements a local contract-validating Atlas test server.
package atlasserver

import (
	"bytes"
	"compress/gzip"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"infradesktop/internal/modules/atlassync"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"time"
)

type RecordedSync struct {
	ReceivedAt time.Time
	KeyID      string
	GzipBytes  int
	OpenBytes  int
	Payload    atlassync.SyncPayload
}

type KeyOverride struct {
	Status     int
	ErrorCode  string
	RetryAfter string
	Once       bool
}

type inviteRecord struct {
	accountName string
	disabled    bool
	used        bool
}

type keyRecord struct {
	collectorID string
	keyID       string
	accountName string
	pubKey      ed25519.PublicKey
	revoked     bool
	lastSeq     uint64
	lastHash    string
	nonces      map[string]time.Time
}

type Server struct {
	HTTP           *httptest.Server
	Now            func() time.Time
	NextCallAfterS int

	mu          sync.Mutex
	seqNum      int
	enrollDelay time.Duration
	invites     map[string]*inviteRecord
	keys        map[string]*keyRecord
	syncs       map[string][]RecordedSync
	overrides   map[string]*KeyOverride
	requests    map[string][]atlassync.SyncRequest
	callCount   int
}

func New() *Server {
	s := &Server{
		NextCallAfterS: 10,
		invites:        make(map[string]*inviteRecord),
		keys:           make(map[string]*keyRecord),
		syncs:          make(map[string][]RecordedSync),
		overrides:      make(map[string]*KeyOverride),
		requests:       make(map[string][]atlassync.SyncRequest),
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/enroll", s.handleEnroll)
	mux.HandleFunc("/v1/sync", s.handleSync)
	s.HTTP = httptest.NewServer(mux)
	return s
}

func (s *Server) Close() { s.HTTP.Close() }

func (s *Server) URL() string { return s.HTTP.URL }

func (s *Server) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

func (s *Server) SetEnrollDelay(d time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.enrollDelay = d
}

func (s *Server) AddInvite(token, accountName string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.invites[sha256Hex(token)] = &inviteRecord{accountName: accountName}
}

func (s *Server) RevokeKey(keyID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if rec, ok := s.keys[keyID]; ok {
		rec.revoked = true
	}
}

func (s *Server) SetOverride(keyID string, ov *KeyOverride) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if ov == nil {
		delete(s.overrides, keyID)
		return
	}
	cp := *ov
	s.overrides[keyID] = &cp
}

func (s *Server) EnqueueRequest(keyID string, req atlassync.SyncRequest) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.requests[keyID] = append(s.requests[keyID], req)
}

func (s *Server) SyncsFor(keyID string) []RecordedSync {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]RecordedSync(nil), s.syncs[keyID]...)
}

func (s *Server) TotalCalls() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.callCount
}

func (s *Server) handleEnroll(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	s.callCount++
	delay := s.enrollDelay
	s.mu.Unlock()
	if delay > 0 {
		time.Sleep(delay)
	}
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "METHOD")
		return
	}
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	if !strings.HasPrefix(auth, "Bearer ") {
		writeErr(w, http.StatusUnauthorized, "INVALID_INVITE")
		return
	}
	tokenHash := sha256Hex(strings.TrimPrefix(auth, "Bearer "))
	var req struct {
		ContractVersion string `json:"contract_version"`
		PublicKey       string `json:"public_key"`
		Proof           string `json:"proof"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "SCHEMA")
		return
	}
	pub, sig, ok := decodeEnrollCrypto(req.PublicKey, req.Proof)
	if !ok || !ed25519.Verify(pub, atlassync.EnrollProofInput(tokenHash, req.PublicKey), sig) {
		writeErr(w, http.StatusBadRequest, "INVALID_PROOF")
		return
	}
	s.completeEnroll(w, tokenHash, pub)
}

func (s *Server) completeEnroll(w http.ResponseWriter, tokenHash string, pub ed25519.PublicKey) {
	s.mu.Lock()
	defer s.mu.Unlock()
	inv, ok := s.invites[tokenHash]
	if !ok || inv.used {
		writeErr(w, http.StatusUnauthorized, "INVALID_INVITE")
		return
	}
	if inv.disabled {
		writeErr(w, http.StatusForbidden, "APP_DISABLED")
		return
	}
	inv.used = true
	s.seqNum++
	colID := fmt.Sprintf("col_%03d", s.seqNum)
	keyID := fmt.Sprintf("key_%03d", s.seqNum)
	s.keys[keyID] = &keyRecord{
		collectorID: colID, keyID: keyID, accountName: inv.accountName,
		pubKey: pub, nonces: make(map[string]time.Time),
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	// ignored: test server response write.
	_ = json.NewEncoder(w).Encode(map[string]string{
		"collector_id": colID, "key_id": keyID, "account_name": inv.accountName,
	})
}

func (s *Server) handleSync(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	s.callCount++
	delay := s.enrollDelay
	s.mu.Unlock()
	if delay > 0 {
		time.Sleep(delay)
	}
	rawBody, err := io.ReadAll(io.LimitReader(r.Body, atlassync.MaxBodyGzipBytes+1))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "READ_ERROR")
		return
	}
	if len(rawBody) > atlassync.MaxBodyGzipBytes {
		writeErr(w, http.StatusRequestEntityTooLarge, "BODY_TOO_LARGE")
		return
	}
	keyID, status, errCode := s.verifySyncHeaders(r, rawBody)
	if status != 0 {
		writeErr(w, status, errCode)
		return
	}
	if s.applyOverride(w, keyID) {
		return
	}
	openBody, status, errCode := decodeSyncBody(r.Header.Get("Content-Encoding"), rawBody)
	if status != 0 {
		writeErr(w, status, errCode)
		return
	}
	s.processSyncJSON(w, keyID, len(rawBody), openBody)
}

type syncHeaders struct {
	method, path, keyID, tsRaw, nonce, contentHash string
	sig                                            []byte
}

func (s *Server) verifySyncHeaders(r *http.Request, rawBody []byte) (string, int, string) {
	h := syncHeaders{
		method: r.Method, path: r.URL.Path,
		keyID: r.Header.Get("X-Atlas-Key"), tsRaw: r.Header.Get("X-Atlas-Timestamp"),
		nonce: r.Header.Get("X-Atlas-Nonce"), contentHash: r.Header.Get("X-Atlas-Content-SHA256"),
	}
	sigB64 := r.Header.Get("X-Atlas-Signature")
	if h.keyID == "" || h.tsRaw == "" || h.nonce == "" || h.contentHash == "" || sigB64 == "" {
		return "", http.StatusUnauthorized, "AUTH"
	}
	ts, err := time.Parse(time.RFC3339, h.tsRaw)
	if err != nil || absDuration(s.now().Sub(ts)) > 5*time.Minute {
		return "", http.StatusUnauthorized, "AUTH"
	}
	sum := sha256.Sum256(rawBody)
	if hex.EncodeToString(sum[:]) != h.contentHash {
		return "", http.StatusUnauthorized, "AUTH"
	}
	sig, err := base64.StdEncoding.DecodeString(sigB64)
	if err != nil || len(sig) != ed25519.SignatureSize {
		return "", http.StatusUnauthorized, "AUTH"
	}
	h.sig = sig
	return s.verifyKeyAndNonce(h)
}

func (s *Server) verifyKeyAndNonce(h syncHeaders) (string, int, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.keys[h.keyID]
	if !ok {
		return "", http.StatusUnauthorized, "AUTH"
	}
	input := atlassync.SigningInput(h.method, h.path, h.keyID, h.tsRaw, h.nonce, h.contentHash)
	if !ed25519.Verify(rec.pubKey, input, h.sig) {
		return "", http.StatusUnauthorized, "AUTH"
	}
	if rec.revoked {
		return "", http.StatusForbidden, "REVOKED"
	}
	now := s.now()
	for n, seenAt := range rec.nonces {
		if now.Sub(seenAt) > 10*time.Minute {
			delete(rec.nonces, n)
		}
	}
	// ignored: only replay presence is checked here.
	if _, replay := rec.nonces[h.nonce]; replay {
		return "", http.StatusConflict, "REPLAY"
	}
	rec.nonces[h.nonce] = now
	return h.keyID, 0, ""
}

func (s *Server) applyOverride(w http.ResponseWriter, keyID string) bool {
	s.mu.Lock()
	ov, ok := s.overrides[keyID]
	if ok && ov.Once {
		delete(s.overrides, keyID)
	}
	s.mu.Unlock()
	if !ok {
		return false
	}
	if ov.RetryAfter != "" {
		w.Header().Set("Retry-After", ov.RetryAfter)
	}
	writeErr(w, ov.Status, ov.ErrorCode)
	return true
}

func (s *Server) processSyncJSON(w http.ResponseWriter, keyID string, gzipBytes int, openBody []byte) {
	var rawMap map[string]any
	if err := json.Unmarshal(openBody, &rawMap); err != nil {
		writeErr(w, http.StatusBadRequest, "SCHEMA")
		return
	}
	if badKey := findForbiddenKey(rawMap); badKey != "" {
		writeErr(w, http.StatusUnprocessableEntity, "FORBIDDEN_FIELD")
		return
	}
	var payload atlassync.SyncPayload
	if err := json.Unmarshal(openBody, &payload); err != nil {
		writeErr(w, http.StatusBadRequest, "SCHEMA")
		return
	}
	if payload.ContractVersion == "" || payload.SentAt == "" || payload.Sequence == 0 {
		writeErr(w, http.StatusBadRequest, "SCHEMA")
		return
	}
	if !strings.HasPrefix(payload.ContractVersion, "1.") {
		writeErr(w, http.StatusUpgradeRequired, "CONTRACT_VERSION")
		return
	}
	s.recordAndReplySync(w, keyID, gzipBytes, len(openBody), openBody, payload)
}

func (s *Server) recordAndReplySync(
	w http.ResponseWriter, keyID string, gzipBytes, openBytes int, openBody []byte, payload atlassync.SyncPayload,
) {
	bodyHash := sha256Hex(string(openBody))
	s.mu.Lock()
	defer s.mu.Unlock()
	rec := s.keys[keyID]
	var resp atlassync.SyncResponse
	resp.NextCallAfterS = s.NextCallAfterS
	resp.ServerTime = s.now().Format(time.RFC3339)
	if payload.Sequence == rec.lastSeq {
		if bodyHash != rec.lastHash {
			writeErr(w, http.StatusConflict, "SEQUENCE_CONFLICT")
			return
		}
		resp.Duplicate = true
	} else if payload.Sequence < rec.lastSeq {
		resp.Stale = true
	} else {
		rec.lastSeq = payload.Sequence
		rec.lastHash = bodyHash
		s.syncs[keyID] = append(s.syncs[keyID], RecordedSync{
			ReceivedAt: time.Now().UTC(), KeyID: keyID,
			GzipBytes: gzipBytes, OpenBytes: openBytes, Payload: payload,
		})
		if payload.SessionsSnapshot != nil {
			resp.Accepted.Sessions = len(payload.SessionsSnapshot.Items)
		}
		resp.Accepted.SessionChanges = len(payload.SessionChanges)
		if payload.InventorySnapshot != nil {
			resp.Accepted.Equipment = len(payload.InventorySnapshot.Equipment)
		}
		resp.Accepted.Events = len(payload.Events)
		resp.Accepted.LiveReadResults = len(payload.LiveReadResults)
	}
	if reqs := s.requests[keyID]; len(reqs) > 0 {
		resp.Requests = reqs
		delete(s.requests, keyID)
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	// ignored: test server response write.
	_ = json.NewEncoder(w).Encode(resp)
}

func decodeEnrollCrypto(pubB64, proofB64 string) (ed25519.PublicKey, []byte, bool) {
	pub, err := base64.StdEncoding.DecodeString(pubB64)
	if err != nil || len(pub) != ed25519.PublicKeySize {
		return nil, nil, false
	}
	sig, err := base64.StdEncoding.DecodeString(proofB64)
	if err != nil || len(sig) != ed25519.SignatureSize {
		return nil, nil, false
	}
	return ed25519.PublicKey(pub), sig, true
}

func decodeSyncBody(encoding string, rawBody []byte) ([]byte, int, string) {
	if !strings.EqualFold(strings.TrimSpace(encoding), "gzip") {
		return rawBody, 0, ""
	}
	gr, err := gzip.NewReader(bytes.NewReader(rawBody))
	if err != nil {
		return nil, http.StatusBadRequest, "INVALID_GZIP"
	}
	defer gr.Close()
	openBody, err := io.ReadAll(io.LimitReader(gr, atlassync.MaxBodyOpenBytes+1))
	if err != nil {
		return nil, http.StatusBadRequest, "INVALID_GZIP"
	}
	if len(openBody) > atlassync.MaxBodyOpenBytes {
		return nil, http.StatusRequestEntityTooLarge, "BODY_TOO_LARGE"
	}
	return openBody, 0, ""
}

func findForbiddenKey(v any) string {
	forbidden := make(map[string]bool)
	for _, k := range atlassync.ForbiddenKeys() {
		forbidden[k] = true
	}
	return walkForbidden(v, forbidden)
}

func walkForbidden(v any, forbidden map[string]bool) string {
	switch node := v.(type) {
	case map[string]any:
		for k, val := range node {
			if forbidden[k] {
				return k
			}
			if found := walkForbidden(val, forbidden); found != "" {
				return found
			}
		}
	case []any:
		for _, item := range node {
			if found := walkForbidden(item, forbidden); found != "" {
				return found
			}
		}
	}
	return ""
}

func writeErr(w http.ResponseWriter, status int, code string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	// ignored: test server error response write.
	_ = json.NewEncoder(w).Encode(map[string]string{"error": code})
}

func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func absDuration(d time.Duration) time.Duration {
	if d < 0 {
		return -d
	}
	return d
}
