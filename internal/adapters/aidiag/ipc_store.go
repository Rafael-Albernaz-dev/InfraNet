package aidiag

import (
	"context"
	"errors"
	"fmt"
	"time"

	"infradesktop/internal/adapters/ipc"
	domaidiag "infradesktop/internal/modules/aidiag"
	"infradesktop/internal/modules/foundation"
)

// IPCDiagStore routes pseudonym sealing/unmasking, query audit, and live-read
// rate limits through the local PC daemon's authenticated IPC and vault.
// No key file or separate SQLite database is ever created in client state.
type IPCDiagStore struct {
	call func(ctx context.Context, op string, in *ipc.AIDiagInput) (*ipc.AIDiagView, foundation.Code)
}

// NewIPCDiagStore creates a store backed by an ipc.InspectClient factory
// pointing strictly to the local PC daemon.
func NewIPCDiagStore(newLocalClient func() *ipc.InspectClient) *IPCDiagStore {
	return &IPCDiagStore{
		call: func(ctx context.Context, op string, in *ipc.AIDiagInput) (*ipc.AIDiagView, foundation.Code) {
			c := newLocalClient()
			defer c.Close()
			return c.AIDiagCall(ctx, op, in)
		},
	}
}

// NewIPCDiagStoreWithCaller creates a store backed by any authenticated IPC caller
// (for example, presentation.App's AccountClient).
func NewIPCDiagStoreWithCaller(
	call func(ctx context.Context, op string, in *ipc.AIDiagInput) (*ipc.AIDiagView, foundation.Code),
) *IPCDiagStore {
	return &IPCDiagStore{call: call}
}

func (s *IPCDiagStore) LookupOrCreate(
	ctx context.Context, companyID string, kind domaidiag.EntityKind, realValue string,
) (string, error) {
	v, code := s.call(ctx, "aidiag.pseudonymize", &ipc.AIDiagInput{
		CompanyID: companyID, Kind: string(kind), Value: realValue,
	})
	if code != foundation.OK || v == nil {
		return "", fmt.Errorf("cofre local indisponivel (%s)", code)
	}
	return v.Alias, nil
}

func (s *IPCDiagStore) Resolve(ctx context.Context, companyID, alias string) (string, bool, error) {
	v, code := s.call(ctx, "aidiag.resolve", &ipc.AIDiagInput{
		CompanyID: companyID, Alias: alias,
	})
	if code == foundation.Unauthenticated {
		return "", false, errors.New("sessao nao autenticada")
	}
	if code != foundation.OK || v == nil {
		return "", false, fmt.Errorf("cofre local indisponivel (%s)", code)
	}
	return v.Value, v.Found, nil
}

func (s *IPCDiagStore) ListCompanyAliases(ctx context.Context, companyID string) (map[string]string, error) {
	v, code := s.call(ctx, "aidiag.list_aliases", &ipc.AIDiagInput{CompanyID: companyID})
	if code != foundation.OK || v == nil {
		return nil, fmt.Errorf("cofre local indisponivel (%s)", code)
	}
	if v.Aliases == nil {
		return map[string]string{}, nil
	}
	return v.Aliases, nil
}

func (s *IPCDiagStore) RecordQuery(ctx context.Context, record domaidiag.AuditRecord) error {
	// ignored: record_query returns only the status code, not a payload view.
	_, code := s.call(ctx, "aidiag.record_query", &ipc.AIDiagInput{Record: &record})
	if code != foundation.OK {
		return auditError(code)
	}
	return nil
}

func (s *IPCDiagStore) ListQueries(ctx context.Context, companyID string, limit int) ([]domaidiag.AuditRecord, error) {
	v, code := s.call(ctx, "aidiag.list_queries", &ipc.AIDiagInput{CompanyID: companyID, Limit: limit})
	if code != foundation.OK || v == nil {
		return nil, auditError(code)
	}
	return v.Records, nil
}

func (s *IPCDiagStore) ListQueryReads(ctx context.Context, companyID, queryID string) ([]domaidiag.AuditRecord, error) {
	v, code := s.call(ctx, "aidiag.list_query_reads", &ipc.AIDiagInput{CompanyID: companyID, QueryID: queryID})
	if code != foundation.OK || v == nil {
		return nil, fmt.Errorf("falha ao listar leituras da consulta (%s)", code)
	}
	return v.Records, nil
}

func (s *IPCDiagStore) AllowLiveRead(
	ctx context.Context, companyID, deviceID string, cfg domaidiag.RateLimitConfig, _ time.Time,
) (bool, string, error) {
	v, code := s.call(ctx, "aidiag.allow_live_read", &ipc.AIDiagInput{
		CompanyID:  companyID,
		DeviceID:   deviceID,
		PerDevice:  cfg.PerDevicePerMinute,
		PerCompany: cfg.PerCompanyPerMinute,
		WindowNS:   int64(cfg.Window),
	})
	if code != foundation.OK || v == nil {
		return false, "", fmt.Errorf("falha ao verificar limite de leitura (%s)", code)
	}
	return v.Allowed, v.Reason, nil
}

func (s *IPCDiagStore) SessionInfo(ctx context.Context) (string, string, string, foundation.Code) {
	v, code := s.call(ctx, "aidiag.session", &ipc.AIDiagInput{})
	if code != foundation.OK || v == nil {
		return "", "", "", code
	}
	return v.UserName, v.UserRole, v.Company, foundation.OK
}

func auditError(code foundation.Code) error {
	switch code {
	case foundation.Unauthenticated:
		return errors.New("sessão não autenticada")
	case foundation.ProfileChanged:
		return errors.New("a empresa aberta mudou")
	case foundation.Denied:
		return errors.New("acesso negado")
	case foundation.Deadline:
		return errors.New("tempo de espera esgotado")
	case foundation.Invalid:
		return errors.New("registro inválido")
	case foundation.Version:
		return errors.New("versões incompatíveis")
	default:
		return errors.New("serviço de histórico indisponível")
	}
}
