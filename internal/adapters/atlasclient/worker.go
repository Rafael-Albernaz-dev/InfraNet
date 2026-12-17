package atlasclient

import (
	"context"
	"infradesktop/internal/adapters/storage"
	"infradesktop/internal/adapters/vault"
	"infradesktop/internal/modules/atlassync"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/inventory"
	"log"
	"time"
)

const (
	DefaultSessionsInterval  = 2 * time.Minute
	DefaultInventoryInterval = time.Hour
	DefaultIdlePollInterval  = 2 * time.Second
)

type WorkerConfig struct {
	Company           string
	CollectorVersion  string
	Store             *storage.Store
	Vault             *vault.Vault
	Client            *Client
	History           *CallHistory
	Pulse             inventory.PulseReader
	LiveRead          liveReadSource
	Now               func() time.Time
	SessionsInterval  time.Duration
	InventoryInterval time.Duration
	IdlePollInterval  time.Duration
}

type stateRecord struct {
	state       string
	now         time.Time
	nextAttempt string
	statusCode  int
	errCode     string
	invHash     string
	sentSess    bool
	sessCount   int
	sentInv     bool
	invCount    int
}

type Worker struct {
	cfg                WorkerConfig
	linkChanged        <-chan struct{}
	attempt            int
	forceFullInventory bool
	lastEventWatermark time.Time
	seenAtWatermark    map[string]bool
	inFlight           *inFlightCall
	liveReadSeen       map[string]time.Time
	sessPartIdx        int
	invPartIdx         int
}

type inFlightCall struct {
	keyID             string
	sequence          uint64
	payload           atlassync.SyncPayload
	ack               storage.AtlasOutboxAck
	liveReadExpiresAt time.Time
	invHash           string
	sentSess          bool
	sessCount         int
	sentInv           bool
	invCount          int
	hasMore           bool
}

func NewWorker(cfg WorkerConfig) *Worker {
	if cfg.SessionsInterval <= 0 {
		cfg.SessionsInterval = DefaultSessionsInterval
	}
	if cfg.InventoryInterval <= 0 {
		cfg.InventoryInterval = DefaultInventoryInterval
	}
	if cfg.IdlePollInterval <= 0 {
		cfg.IdlePollInterval = DefaultIdlePollInterval
	}
	return &Worker{cfg: cfg, liveReadSeen: make(map[string]time.Time)}
}

func (w *Worker) now() time.Time {
	if w.cfg.Now != nil {
		return w.cfg.Now().UTC()
	}
	return time.Now().UTC()
}

func (w *Worker) client() *Client {
	if w.cfg.Client != nil {
		return w.cfg.Client
	}
	return &Client{Now: w.now}
}

func (w *Worker) Run(ctx context.Context) {
	wake := w.cfg.Store.AtlasWake(ctx, w.cfg.Company)
	for ctx.Err() == nil {
		changed := w.cfg.Store.AtlasLinkChanged(ctx, w.cfg.Company)
		if w.linkChanged != nil && changed != w.linkChanged {
			w.inFlight = nil
			w.attempt, w.sessPartIdx, w.invPartIdx = 0, 0, 0
		}
		w.linkChanged = changed
		wait, allowWake := w.Step(ctx)
		if wait > 0 {
			w.sleep(ctx, wait, wake, allowWake)
		}
	}
}

func (w *Worker) sleep(ctx context.Context, wait time.Duration, wake <-chan struct{}, allowWake bool) {
	timer := time.NewTimer(wait)
	defer timer.Stop()
	if !allowWake {
		wake = nil
	}
	select {
	case <-ctx.Done():
	case <-timer.C:
	case <-w.linkChanged:
	case <-wake:
	}
}

func (w *Worker) Step(ctx context.Context) (time.Duration, bool) {
	rec, code := w.cfg.Store.ReadAtlasLink(ctx, w.cfg.Company)
	if code != equipment.OK || rec == nil {
		w.inFlight = nil
		w.attempt = 0
		return w.cfg.IdlePollInterval, true
	}
	// A commit between subscribing and reading may already have replaced the link.
	select {
	case <-w.linkChanged:
		return 0, true
	default:
	}
	if rec.State == "REVOGADO" || rec.State == "VERSAO" {
		w.inFlight = nil
		return w.cfg.IdlePollInterval, true
	}
	if w.inFlight != nil && w.inFlight.keyID != rec.KeyID {
		w.inFlight = nil
		w.attempt = 0
	}
	now := w.now()
	w.refreshOutbox(ctx, rec, now)
	return w.sendNext(ctx, rec, now)
}

func (w *Worker) sendNext(ctx context.Context, rec *atlassync.LinkRecord, now time.Time) (time.Duration, bool) {
	call, code := w.prepareCall(ctx, rec, now)
	if code != equipment.OK {
		return 10 * time.Second, true
	}
	privKey, code := w.openKey(ctx, rec)
	if code != equipment.OK {
		w.persistState(ctx, rec, stateRecord{state: "AUTENTICACAO", now: now, errCode: "VAULT_UNAVAILABLE"})
		return 10 * time.Second, false
	}
	defer clear(privKey)

	syncCtx := ctx
	if !call.liveReadExpiresAt.IsZero() {
		left := call.liveReadExpiresAt.Sub(w.now())
		if left <= 0 {
			w.inFlight = nil
			return 0, true
		}
		var cancel context.CancelFunc
		syncCtx, cancel = context.WithTimeout(ctx, left)
		defer cancel()
	}
	started := time.Now()
	res, err := w.client().Sync(syncCtx, rec.Endpoint, rec.KeyID, privKey, call.payload)
	durationMS := time.Since(started).Milliseconds()
	select {
	case <-w.linkChanged:
		return 0, true
	default:
	}
	w.logFirstSync(rec, res.StatusCode)
	if err != nil {
		w.attempt++
		w.inFlight = nil
		reaction := atlassync.ClassifyResponse(0, "", 0, w.attempt)
		w.cfg.History.Record(w.cfg.Company, summarizeSyncCall(call.payload, now, 0, "NETWORK", durationMS), 0, now)
		nextAt := nextAttemptStr(now, reaction.After)
		w.persistState(ctx, rec, stateRecord{
			state: reaction.State, now: now, nextAttempt: nextAt, errCode: "NETWORK",
		})
		return reaction.After, false
	}
	acceptedChanges := 0
	if res.StatusCode == 200 {
		acceptedChanges = len(call.payload.SessionChanges)
	}
	w.cfg.History.Record(w.cfg.Company, summarizeSyncCall(call.payload, now, res.StatusCode, res.ErrorCode, durationMS), acceptedChanges, now)
	return w.handleResponse(ctx, rec, call, res, now)
}

func (w *Worker) logFirstSync(rec *atlassync.LinkRecord, status int) {
	if rec.LastCallAt != "" {
		return
	}
	linked, err := time.Parse(time.RFC3339Nano, rec.LinkedAt)
	if err != nil {
		return
	}
	log.Printf("atlas event=first_sync company=%s key_id=%s status=%d after_link_ms=%d",
		w.cfg.Company, rec.KeyID, status, w.now().Sub(linked).Milliseconds())
}

func (w *Worker) prepareCall(ctx context.Context, rec *atlassync.LinkRecord, now time.Time) (*inFlightCall, equipment.Code) {
	if w.inFlight != nil && (w.inFlight.liveReadExpiresAt.IsZero() || now.Before(w.inFlight.liveReadExpiresAt)) {
		return w.inFlight, equipment.OK
	}
	w.inFlight = nil
	batch, code := w.cfg.Store.LoadAtlasOutbox(ctx, w.cfg.Company, now)
	if code != equipment.OK {
		return nil, code
	}
	seq, code := w.cfg.Store.AdvanceAtlasSequence(ctx, w.cfg.Company)
	if code != equipment.OK {
		return nil, code
	}
	payload := atlassync.SyncPayload{
		ContractVersion:  atlassync.ContractVersion,
		CollectorVersion: w.cfg.CollectorVersion,
		Sequence:         seq,
		SentAt:           now.Format(time.RFC3339),
	}
	call := &inFlightCall{keyID: rec.KeyID, sequence: seq, hasMore: batch.HasMore}
	w.attachSnapshots(&payload, call, batch)
	if len(batch.SessionChanges) > 0 {
		payload.SessionChanges = batch.SessionChanges
		call.ack.ChangeIDs = collectChangeIDs(batch.SessionChanges)
	}
	if len(batch.Events) > 0 {
		payload.Events = batch.Events
		call.ack.EventIDs = collectEventIDs(batch.Events)
	}
	if len(batch.LiveReadResults) > 0 {
		payload.LiveReadResults = batch.LiveReadResults
		call.ack.LiveReadRequestIDs = collectLiveReadIDs(batch.LiveReadResults)
	}
	call.liveReadExpiresAt = batch.LiveReadExpiresAt
	call.payload = payload
	w.inFlight = call
	return call, equipment.OK
}

func (w *Worker) attachSnapshots(payload *atlassync.SyncPayload, call *inFlightCall, batch storage.AtlasPendingBatch) {
	if len(batch.SessionsParts) > 0 {
		if w.sessPartIdx >= len(batch.SessionsParts) {
			w.sessPartIdx = 0
		}
		part := batch.SessionsParts[w.sessPartIdx]
		payload.SessionsSnapshot = &part
		if w.sessPartIdx == len(batch.SessionsParts)-1 {
			call.ack.SessionsSnapshotID = batch.SessionsSnapshotID
			call.sentSess = true
			total := 0
			for _, p := range batch.SessionsParts {
				total += len(p.Items)
			}
			call.sessCount = total
		}
	}
	if len(batch.InventoryParts) > 0 {
		if w.invPartIdx >= len(batch.InventoryParts) {
			w.invPartIdx = 0
		}
		part := batch.InventoryParts[w.invPartIdx]
		payload.InventorySnapshot = &part
		if w.invPartIdx == len(batch.InventoryParts)-1 {
			call.ack.InventorySnapshotID = batch.InventorySnapshotID
			call.invHash = inventoryContentHash(batch.InventoryParts)
			call.sentInv = true
			total := 0
			for _, p := range batch.InventoryParts {
				total += len(p.Equipment)
			}
			call.invCount = total
		}
	}
}

func (w *Worker) handleResponse(
	ctx context.Context, rec *atlassync.LinkRecord, call *inFlightCall, res SyncCallResult, now time.Time,
) (time.Duration, bool) {
	if res.StatusCode == 200 {
		w.attempt = 0
	} else {
		w.attempt++
	}
	reaction := atlassync.ClassifyResponse(res.StatusCode, res.RetryAfter, res.Response.NextCallAfterS, w.attempt)
	switch reaction.Kind {
	case atlassync.ReactNext:
		_ = w.cfg.Store.AckAtlasOutbox(ctx, w.cfg.Company, call.ack) // ignored: idempotent ack.
		w.inFlight = nil
		moreParts := w.advancePartCursors(call)
		w.applyServerRequests(ctx, rec.KeyID, res.Response.Requests)
		w.persistState(ctx, rec, stateRecord{
			state: reaction.State, now: now, nextAttempt: nextAttemptStr(now, reaction.After),
			statusCode: res.StatusCode, invHash: call.invHash,
			sentSess: call.sentSess, sessCount: call.sessCount,
			sentInv: call.sentInv, invCount: call.invCount,
		})
		if moreParts || call.hasMore {
			return 0, true
		}
		return reaction.After, true
	case atlassync.ReactDrop:
		_ = w.cfg.Store.AckAtlasOutbox(ctx, w.cfg.Company, call.ack) // ignored: drop rejected batch.
		w.inFlight = nil
		w.sessPartIdx, w.invPartIdx, w.attempt = 0, 0, 0
		w.persistState(ctx, rec, stateRecord{
			state: reaction.State, now: now, nextAttempt: nextAttemptStr(now, reaction.After),
			statusCode: res.StatusCode, errCode: res.ErrorCode,
		})
		return reaction.After, true
	case atlassync.ReactStop:
		w.inFlight = nil
		w.persistState(ctx, rec, stateRecord{state: reaction.State, now: now, statusCode: res.StatusCode, errCode: res.ErrorCode})
		log.Printf("atlas event=sync_stopped company=%s key_id=%s status=%d state=%s", w.cfg.Company, rec.KeyID, res.StatusCode, reaction.State)
		return w.cfg.IdlePollInterval, true
	default:
		if res.StatusCode != 409 || res.ErrorCode == "SEQUENCE_CONFLICT" {
			w.inFlight = nil
		}
		w.persistState(ctx, rec, stateRecord{
			state: reaction.State, now: now, nextAttempt: nextAttemptStr(now, reaction.After),
			statusCode: res.StatusCode, errCode: res.ErrorCode,
		})
		allowWake := res.StatusCode != 429
		return reaction.After, allowWake
	}
}

func (w *Worker) advancePartCursors(call *inFlightCall) bool {
	more := false
	if call.payload.SessionsSnapshot != nil {
		if call.sentSess {
			w.sessPartIdx = 0
		} else {
			w.sessPartIdx++
			more = true
		}
	}
	if call.payload.InventorySnapshot != nil {
		if call.sentInv {
			w.invPartIdx = 0
		} else {
			w.invPartIdx++
			more = true
		}
	}
	return more
}

func nextAttemptStr(now time.Time, after time.Duration) string {
	if after <= 0 {
		return ""
	}
	return now.Add(after).UTC().Format(time.RFC3339)
}

func (w *Worker) persistState(ctx context.Context, rec *atlassync.LinkRecord, st stateRecord) {
	nowStr := st.now.Format(time.RFC3339)
	stateSince := rec.StateSince
	if stateSince == "" || st.state != rec.State {
		stateSince = nowStr
	}
	upd := storage.AtlasStateUpdate{
		KeyID:              rec.KeyID,
		State:              st.state,
		StateSince:         stateSince,
		NextAttemptAt:      st.nextAttempt,
		LastCallAt:         nowStr,
		LastStatusCode:     st.statusCode,
		LastError:          st.errCode,
		LastInventoryHash:  rec.LastInventoryHash,
		LastInventoryAt:    rec.LastInventoryAt,
		LastInventoryCount: rec.LastInventoryCount,
		LastSessionsAt:     rec.LastSessionsAt,
		LastSessionsCount:  rec.LastSessionsCount,
		LastEventsAt:       rec.LastEventsAt,
	}
	if st.sentSess {
		upd.LastSessionsAt = nowStr
		upd.LastSessionsCount = st.sessCount
	}
	if st.sentInv {
		upd.LastInventoryAt = nowStr
		upd.LastInventoryCount = st.invCount
		if st.invHash != "" {
			upd.LastInventoryHash = st.invHash
		}
	}
	if st.errCode == "VAULT_UNAVAILABLE" {
		upd.LastCallAt = rec.LastCallAt
	}
	_ = w.cfg.Store.UpdateAtlasSyncState(ctx, w.cfg.Company, upd) // ignored: status update is best-effort.
}

func (w *Worker) openKey(ctx context.Context, rec *atlassync.LinkRecord) ([]byte, equipment.Code) {
	inst, wrapped, code := w.cfg.Store.AtlasVaultContext(ctx, w.cfg.Company)
	if code != equipment.OK {
		return nil, code
	}
	return w.cfg.Vault.OpenAtlasKey(inst, w.cfg.Company, rec.KeyID, rec.SealedPrivateKey, wrapped)
}
