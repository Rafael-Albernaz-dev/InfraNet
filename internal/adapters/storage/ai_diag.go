package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"infradesktop/internal/adapters/vault"
	"infradesktop/internal/modules/access"
	"infradesktop/internal/modules/aidiag"
	"infradesktop/internal/modules/equipment"
)

const aiDiagInstallation = "local-pc"

var errVaultUnavailable = errors.New("cofre local indisponivel")

// AIDiagStore persists encrypted company-scoped pseudonyms and AI query audit
// records in the local 0600 SQLite database.
type AIDiagStore struct {
	store *Store
	vault *vault.Vault
}

func (s *Store) AIDiagStore(v *vault.Vault) *AIDiagStore {
	return &AIDiagStore{store: s, vault: v}
}

func (a *AIDiagStore) LookupOrCreate(
	ctx context.Context, companyID string, kind aidiag.EntityKind, realValue string,
) (string, error) {
	if a == nil || a.store == nil || a.vault == nil {
		return "", errVaultUnavailable
	}
	normalized := strings.TrimSpace(realValue)
	if companyID == "" || normalized == "" {
		return "", errors.New("identificador invalido")
	}
	tag, code := a.vault.PseudonymTag(companyID, string(kind), normalized)
	if code != equipment.OK {
		return "", errVaultUnavailable
	}
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	return a.lookupOrCreateLocked(ctx, companyID, kind, tag, normalized)
}

func (a *AIDiagStore) lookupOrCreateLocked(
	ctx context.Context, companyID string, kind aidiag.EntityKind, tag, value string,
) (string, error) {
	tx, err := a.store.db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var existing string
	err = tx.QueryRowContext(ctx,
		`SELECT alias FROM ai_pseudonyms WHERE company_id=? AND kind=? AND hmac_tag=?`,
		companyID, string(kind), tag).Scan(&existing)
	if err == nil {
		return existing, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	seq, err := nextPseudonymSeq(ctx, tx, companyID, string(kind))
	if err != nil {
		return "", err
	}
	alias := fmt.Sprintf("%s-%04d", kind, seq)
	sealed, wrapped, code := a.vault.SealPseudonym(aiDiagInstallation, companyID, alias, value, nil)
	if code != equipment.OK {
		return "", errVaultUnavailable
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	// ignored: row ID is not needed for pseudonym insert.
	_, err = tx.ExecContext(ctx,
		`INSERT INTO ai_pseudonyms(company_id,kind,hmac_tag,alias,sealed_value,wrapped_key,created_at)
		 VALUES(?,?,?,?,?,?,?)`,
		companyID, string(kind), tag, alias, sealed, wrapped, now)
	if err != nil {
		return "", err
	}
	if err := tx.Commit(); err != nil {
		return "", err
	}
	return alias, nil
}

func nextPseudonymSeq(ctx context.Context, tx *sql.Tx, companyID, kind string) (int64, error) {
	var seq int64
	err := tx.QueryRowContext(ctx,
		`SELECT next_seq FROM ai_pseudonym_seq WHERE company_id=? AND kind=?`, companyID, kind).Scan(&seq)
	if errors.Is(err, sql.ErrNoRows) {
		seq = 1
		// ignored: row count is not needed when initializing the sequence row.
		if _, err = tx.ExecContext(ctx,
			`INSERT INTO ai_pseudonym_seq(company_id,kind,next_seq) VALUES(?,?,2)`, companyID, kind); err != nil {
			return 0, err
		}
		return seq, nil
	}
	if err != nil {
		return 0, err
	}
	// ignored: row count is not needed when incrementing the sequence row.
	if _, err = tx.ExecContext(ctx,
		`UPDATE ai_pseudonym_seq SET next_seq=? WHERE company_id=? AND kind=?`, seq+1, companyID, kind); err != nil {
		return 0, err
	}
	return seq, nil
}

func (a *AIDiagStore) Resolve(ctx context.Context, companyID, alias string) (string, bool, error) {
	if a == nil || a.store == nil || a.vault == nil {
		return "", false, errVaultUnavailable
	}
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	var sealed, wrapped []byte
	err := a.store.db.QueryRowContext(ctx,
		`SELECT sealed_value,wrapped_key FROM ai_pseudonyms WHERE company_id=? AND alias=?`,
		companyID, alias).Scan(&sealed, &wrapped)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	plain, code := a.vault.OpenPseudonym(aiDiagInstallation, companyID, alias, sealed, wrapped)
	if code != equipment.OK {
		return "", false, errVaultUnavailable
	}
	return plain, true, nil
}

func (a *AIDiagStore) ListCompanyAliases(ctx context.Context, companyID string) (map[string]string, error) {
	if a == nil || a.store == nil || a.vault == nil {
		return nil, errVaultUnavailable
	}
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	rows, err := a.store.db.QueryContext(ctx,
		`SELECT alias,sealed_value,wrapped_key FROM ai_pseudonyms WHERE company_id=?`, companyID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var alias string
		var sealed, wrapped []byte
		if err := rows.Scan(&alias, &sealed, &wrapped); err != nil {
			return nil, err
		}
		plain, code := a.vault.OpenPseudonym(aiDiagInstallation, companyID, alias, sealed, wrapped)
		if code != equipment.OK {
			return nil, errVaultUnavailable
		}
		out[alias] = plain
	}
	return out, rows.Err()
}

func (a *AIDiagStore) RecordQuery(ctx context.Context, record aidiag.AuditRecord) error {
	if a == nil || a.store == nil {
		return errors.New("armazenamento indisponivel")
	}
	id := record.ID
	if id == "" {
		id = uuid.NewString()
	}
	createdAt := record.CreatedAt
	if createdAt.IsZero() {
		createdAt = time.Now().UTC()
	}
	toolsJSON, targetsJSON, stepsJSON, err := marshalAuditSlices(record)
	if err != nil {
		return err
	}
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	// ignored: row count is not needed for audit insert.
	_, err = a.store.db.ExecContext(ctx,
		`INSERT INTO ai_query_audit(
			id,query_id,user_name,user_role,company_id,provider,model,effort,tools_json,targets_json,
			scope_label,question,question_masked,answer,steps_json,duration_ms,status,reason,created_at
		) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		id, record.QueryID, record.UserName, string(record.UserRole), record.CompanyID, string(record.Provider),
		record.Model, record.Effort, toolsJSON, targetsJSON, record.ScopeLabel, record.Question, record.QuestionMasked,
		record.Answer, stepsJSON, record.DurationMS, string(record.Status), record.Reason,
		createdAt.UTC().Format(time.RFC3339Nano))
	return err
}

func marshalAuditSlices(record aidiag.AuditRecord) (string, string, string, error) {
	toolsJSON, err := json.Marshal(nonNilSlice(record.Tools))
	if err != nil {
		return "", "", "", err
	}
	targetsJSON, err := json.Marshal(nonNilSlice(record.Targets))
	if err != nil {
		return "", "", "", err
	}
	stepsJSON, err := json.Marshal(nonNilSlice(record.Steps))
	if err != nil {
		return "", "", "", err
	}
	return string(toolsJSON), string(targetsJSON), string(stepsJSON), nil
}

func (a *AIDiagStore) ListQueries(ctx context.Context, companyID string, limit int) ([]aidiag.AuditRecord, error) {
	if a == nil || a.store == nil {
		return nil, errors.New("armazenamento indisponivel")
	}
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	rows, err := a.store.db.QueryContext(ctx,
		`SELECT id,query_id,user_name,user_role,company_id,provider,model,effort,tools_json,targets_json,
			scope_label,question,question_masked,answer,steps_json,duration_ms,status,reason,created_at
		 FROM ai_query_audit WHERE company_id=? ORDER BY created_at DESC LIMIT ?`, companyID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanAuditRows(rows)
}

func (a *AIDiagStore) ListQueryReads(ctx context.Context, companyID, queryID string) ([]aidiag.AuditRecord, error) {
	if a == nil || a.store == nil {
		return nil, errors.New("armazenamento indisponivel")
	}
	if strings.TrimSpace(queryID) == "" {
		return []aidiag.AuditRecord{}, nil
	}
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	rows, err := a.store.db.QueryContext(ctx,
		`SELECT id,query_id,user_name,user_role,company_id,provider,model,effort,tools_json,targets_json,
			scope_label,question,question_masked,answer,steps_json,duration_ms,status,reason,created_at
		 FROM ai_query_audit WHERE company_id=? AND query_id=? ORDER BY created_at ASC`, companyID, queryID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanAuditRows(rows)
}

// AllowLiveRead enforces per-device and per-company sliding-window limits
// atomically in SQLite so separate MCP processes share the same quota.
func (a *AIDiagStore) AllowLiveRead(
	ctx context.Context, companyID, deviceID string, cfg aidiag.RateLimitConfig, now time.Time,
) (bool, string, error) {
	if a == nil || a.store == nil {
		return false, "", errors.New("armazenamento indisponivel")
	}
	def := aidiag.DefaultRateLimitConfig()
	if cfg.PerDevicePerMinute <= 0 {
		cfg.PerDevicePerMinute = def.PerDevicePerMinute
	}
	if cfg.PerCompanyPerMinute <= 0 {
		cfg.PerCompanyPerMinute = def.PerCompanyPerMinute
	}
	if cfg.Window <= 0 {
		cfg.Window = def.Window
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	cutoffNS := now.Add(-cfg.Window).UnixNano()
	nowNS := now.UnixNano()

	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	tx, err := a.store.db.BeginTx(ctx, nil)
	if err != nil {
		return false, "", err
	}
	defer tx.Rollback()
	// ignored: pruned row count is not needed.
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM ai_live_rate_limit WHERE company_id=? AND created_at_ns<=?`, companyID, cutoffNS); err != nil {
		return false, "", err
	}
	var devCount int
	if err := tx.QueryRowContext(ctx,
		`SELECT count(*) FROM ai_live_rate_limit WHERE company_id=? AND device_id=? AND created_at_ns>?`,
		companyID, deviceID, cutoffNS).Scan(&devCount); err != nil {
		return false, "", err
	}
	if devCount >= cfg.PerDevicePerMinute {
		return false, "limite por minuto do equipamento atingido", nil
	}
	var compCount int
	if err := tx.QueryRowContext(ctx,
		`SELECT count(*) FROM ai_live_rate_limit WHERE company_id=? AND created_at_ns>?`,
		companyID, cutoffNS).Scan(&compCount); err != nil {
		return false, "", err
	}
	if compCount >= cfg.PerCompanyPerMinute {
		return false, "limite por minuto da empresa atingido", nil
	}
	// ignored: inserted row ID is not needed for rate-limit log.
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO ai_live_rate_limit(company_id,device_id,created_at_ns) VALUES(?,?,?)`,
		companyID, deviceID, nowNS); err != nil {
		return false, "", err
	}
	if err := tx.Commit(); err != nil {
		return false, "", err
	}
	return true, "", nil
}

func scanAuditRows(rows *sql.Rows) ([]aidiag.AuditRecord, error) {
	var out []aidiag.AuditRecord
	for rows.Next() {
		var rec aidiag.AuditRecord
		var role, provider, status, toolsJSON, targetsJSON, stepsJSON, createdAt string
		err := rows.Scan(&rec.ID, &rec.QueryID, &rec.UserName, &role, &rec.CompanyID, &provider, &rec.Model, &rec.Effort,
			&toolsJSON, &targetsJSON, &rec.ScopeLabel, &rec.Question, &rec.QuestionMasked, &rec.Answer,
			&stepsJSON, &rec.DurationMS, &status, &rec.Reason, &createdAt)
		if err != nil {
			return nil, err
		}
		if rec.Question == "" && rec.QuestionMasked != "" {
			rec.Question = rec.QuestionMasked
		}
		rec.UserRole = access.Role(role)
		rec.Provider = aidiag.Provider(provider)
		rec.Status = aidiag.Code(status)
		// ignored: fallback to empty slices only if historical JSON was malformed.
		_ = json.Unmarshal([]byte(toolsJSON), &rec.Tools)
		// ignored: fallback to empty slices only if historical JSON was malformed.
		_ = json.Unmarshal([]byte(targetsJSON), &rec.Targets)
		// ignored: fallback to empty slices only if historical JSON was malformed.
		_ = json.Unmarshal([]byte(stepsJSON), &rec.Steps)
		if ts, parseErr := time.Parse(time.RFC3339Nano, createdAt); parseErr == nil {
			rec.CreatedAt = ts
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

func nonNilSlice(items []string) []string {
	if items == nil {
		return []string{}
	}
	return items
}
