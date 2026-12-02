package ipc

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"

	"infradesktop/internal/adapters/storage"
	"infradesktop/internal/modules/access"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/foundation"
	"infradesktop/internal/modules/pulse"
)

const CollectorChunkBytes = 40 * 1024
const collectorTransferTTL = 15 * time.Minute
const collectorTransferLimit = 512 * 1024 * 1024

type CollectorFile struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
}

type CollectorInput struct {
	SelectedOnly bool                          `json:"selected_only,omitempty"`
	Paused       bool                          `json:"paused,omitempty"`
	ID           string                        `json:"id,omitempty"`
	Number       int                           `json:"number,omitempty"`
	Offset       int64                         `json:"offset,omitempty"`
	Chunk        []byte                        `json:"chunk,omitempty"`
	Files        []CollectorFile               `json:"files,omitempty"`
	Keys         []storage.CollectorCompanyKey `json:"keys,omitempty"`
}

type CollectorResult struct {
	MachineName    string                        `json:"machine_name,omitempty"`
	EquipmentCount int                           `json:"equipment_count"`
	CollectionAge  int64                         `json:"collection_age"`
	ID             string                        `json:"id,omitempty"`
	Files          []CollectorFile               `json:"files,omitempty"`
	Keys           []storage.CollectorCompanyKey `json:"keys,omitempty"`
	Chunk          []byte                        `json:"chunk,omitempty"`
	Empty          bool                          `json:"empty"`
	Health         *pulse.CollectorHealth        `json:"health,omitempty"`
}

type collectorVault interface {
	storage.CompanyKeyExporter
	storage.CompanyKeyImporter
}

type collectorTransfer struct {
	root     string
	store    *storage.Store
	vault    collectorVault
	pending  func(string) int
	metrics  processMetricSampler
	mu       sync.Mutex
	export   *collectorExport
	incoming *collectorImport
}

type collectorExport struct {
	snapshot  *storage.CollectorSnapshot
	cipher    *collectorSnapshotCipher
	files     []CollectorFile
	owner, id string
	expires   time.Time
}

type collectorImport struct {
	owner, id, dir string
	cipher         *collectorSnapshotCipher
	files          []CollectorFile
	number         int
	offset         int64
}

func (s *Server) AttachCollectorTransfer(root string, store *storage.Store, vault collectorVault) {
	s.collectorTransfer = &collectorTransfer{root: root, store: store, vault: vault}
	s.StartBackground(s.collectorTransfer.expireExports)
}

func (s *Server) SetCollectorPending(fn func(string) int) {
	if s.collectorTransfer != nil {
		s.collectorTransfer.pending = fn
	}
}

func isCollectorTransfer(op string) bool {
	switch op {
	case "collector.status", "collector.health", "collector.pause-local",
		"collector.export-start", "collector.export-chunk", "collector.export-finish",
		"collector.import-start", "collector.import-chunk", "collector.import-finish", "collector.import-recover":
		return true
	}
	return false
}

func isCollectorImport(op string) bool {
	switch op {
	case "collector.import-start", "collector.import-chunk", "collector.import-finish":
		return true
	}
	return false
}

func (s *Server) dispatchCollector(ctx context.Context, uid uint32, q Request, owner string, bootstrap bool) Response {
	r := Response{Version: 1, RequestID: q.RequestID, Code: foundation.Denied}
	t := s.collectorTransfer
	if t == nil || q.Collector == nil || subtle.ConstantTimeCompare([]byte(q.Capability), []byte(s.capability)) != 1 {
		return r
	}
	command := accessCommand(q, owner, access.Branding{})
	if !bootstrap && q.Op == "collector.import-recover" {
		return s.recoverCollectorImport(ctx, uid, q, command, r)
	}
	if bootstrap && isCollectorImport(q.Op) {
		return s.finishCollectorImport(ctx, uid, q, command, r)
	}
	data, code := s.collectorNonImport(ctx, uid, q, command)
	r.Code = code
	if code == foundation.OK {
		r.Data = s.collectorData(data)
	}
	return r
}

func (s *Server) collectorNonImport(ctx context.Context, uid uint32, q Request, command access.Command) (CollectorResult, foundation.Code) {
	t := s.collectorTransfer
	switch {
	case q.Op == "collector.status":
		return s.collectorHealth(ctx, uid, command), foundation.OK
	case q.Op == "collector.health":
		return s.collectorReadHealth(ctx, uid, command)
	case s.collector != nil || isCollectorImport(q.Op):
		return CollectorResult{}, foundation.Denied
	case q.Op == "collector.pause-local":
		if q.Collector.SelectedOnly {
			code := s.account.SetCompanyCollectionPaused(ctx, uid, command, q.Collector.Paused)
			return CollectorResult{}, foundation.Code(code)
		}
		code := s.account.SetCollectionPaused(ctx, uid, command, q.Collector.Paused)
		return CollectorResult{}, foundation.Code(code)
	case s.account.CollectorExportAllowed(ctx, uid, command) == access.OK:
		return t.exportRequest(ctx, command.Owner, q)
	default:
		return CollectorResult{}, foundation.Denied
	}
}

func (s *Server) collectorHealth(ctx context.Context, uid uint32, command access.Command) CollectorResult {
	store := s.collectorTransfer.store
	out := CollectorResult{Empty: store.CollectorEmpty(ctx), CollectionAge: -1}
	if name, machine := s.account.Actor(ctx, uid, command); name != "" {
		out.MachineName = machine
		out.EquipmentCount, out.CollectionAge = store.CollectorCompanySamplingStatus(ctx, command.Profile, time.Now())
	}
	return out
}

func (s *Server) collectorReadHealth(ctx context.Context, uid uint32, command access.Command) (CollectorResult, foundation.Code) {
	// ignored: only actor authentication is needed; machine name is unused here.
	if name, _ := s.account.Actor(ctx, uid, command); name == "" || command.Profile == "" {
		return CollectorResult{}, foundation.Denied
	}
	t := s.collectorTransfer
	health, code := t.store.ReadCollectorHealth(ctx, command.Profile, time.Now())
	if code != equipment.OK {
		return CollectorResult{}, foundation.Code(code)
	}
	srv := t.metrics.sample(t.root)
	srv.DBBytes = health.Server.DBBytes
	health.Server = srv
	if t.pending != nil {
		health.QueuePending = t.pending(command.Profile)
	}
	return CollectorResult{Health: &health, CollectionAge: -1}, foundation.OK
}

func (s *Server) finishCollectorImport(ctx context.Context, uid uint32, q Request, command access.Command, r Response) Response {
	if s.collector == nil || !s.collector.bootstrapAllowed(ctx, q.machineID) {
		return r
	}
	data, code := s.collector.importStaged(ctx, command.Owner, q)
	r.Code = code
	if code != foundation.OK {
		return r
	}
	if q.Op != "collector.import-finish" {
		r.Data = s.collectorData(data)
		return r
	}
	v, c := s.account.OpenMigratedAdmin(ctx, uid, command)
	r.Code = foundation.Code(c)
	if c == access.OK {
		r.Data = accessData(v, s.identity.Instance, int64(time.Since(s.started)/time.Second))
	}
	return r
}

func (s *Server) recoverCollectorImport(
	ctx context.Context, uid uint32, q Request, command access.Command, r Response,
) Response {
	if s.collector == nil {
		return r
	}
	b := s.collector.bootstrap
	if q.machineID != b.id || !time.Now().Before(b.expires) ||
		!s.collectorTransfer.store.CollectorMigrationPublished(ctx, b.id, q.Collector.ID) {
		return r
	}
	v, code := s.account.OpenMigratedAdmin(ctx, uid, command)
	r.Code = foundation.Code(code)
	if code == access.OK {
		r.Data = accessData(v, s.identity.Instance, int64(time.Since(s.started)/time.Second))
	}
	return r
}

func (s *Server) collectorData(data CollectorResult) *Data {
	return &Data{Collector: &data, ContractRevision: ProductRevision, ProductVersion: ProductVersion,
		Instance: s.identity.Instance, Heartbeat: int64(time.Since(s.started) / time.Second)}
}

func validateCollector(b []byte, q Request, fields map[string]json.RawMessage) (Request, foundation.Code) {
	if q.ContractRevision != ProductRevision {
		return q, foundation.Version
	}
	allowed := map[string]bool{"version": true, "request_id": true, "op": true, "capability": true,
		"contract_revision": true, "profile_id": true, "activation_id": true, "session": true, "collector": true}
	if q.Collector == nil || strict(fields["collector"], q.Collector) != nil {
		return q, foundation.Invalid
	}
	return validateEnvelope(q, b, fields, allowed)
}

func collectorFiles(snapshot *storage.CollectorSnapshot) ([]CollectorFile, error) {
	files := make([]CollectorFile, 0, len(snapshot.Files))
	for _, name := range snapshot.Files {
		info, err := os.Stat(filepath.Join(snapshot.Directory, name))
		if err != nil {
			return nil, err
		}
		files = append(files, CollectorFile{Name: name, Size: info.Size()})
	}
	return files, nil
}
