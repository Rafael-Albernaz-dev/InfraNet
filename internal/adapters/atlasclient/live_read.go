package atlasclient

import (
	"context"
	"infradesktop/internal/adapters/storage"
	"infradesktop/internal/modules/atlassync"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/pppoe"
	"infradesktop/internal/modules/pulse"
	"log"
	"sort"
	"time"
)

const (
	liveReadLead = 5 * time.Second
	readFailed   = "READ_FAILED"
	readTimeout  = "READ_TIMEOUT"
	catalogGap   = "CATALOG_INCOMPLETE"
)

type liveReadSource interface {
	RequestPPPReads(string, []string, time.Time)
	PPPReads(string, []string) (map[string]pulse.PPPReading, <-chan struct{})
}

type liveReadRequest struct {
	key, id, login    string
	received, expires time.Time
}

type liveReadTarget struct {
	id       string
	entry    *equipment.PPPEntry
	complete bool
}

type liveReadAnswer struct {
	device   string
	row      equipment.PPRow
	observed time.Time
	problem  string
}

func (w *Worker) applyServerRequests(ctx context.Context, key string, requests []atlassync.SyncRequest) {
	now := w.now()
	for id, until := range w.liveReadSeen {
		if !now.Before(until) {
			delete(w.liveReadSeen, id)
		}
	}
	for _, req := range requests {
		switch req.Type {
		case "FULL_INVENTORY":
			w.forceFullInventory = true
		case "LIVE_READ":
			w.startLiveRead(ctx, req, key, now)
		}
	}
}

func (w *Worker) startLiveRead(ctx context.Context, req atlassync.SyncRequest, key string, received time.Time) {
	expires, err := time.Parse(time.RFC3339Nano, req.ExpiresAt)
	if err != nil || !received.Before(expires) || req.RequestID == "" || req.Login == "" {
		return
	}
	id := key + "\x00" + req.RequestID
	// ignored: Deduplication only uses membership; expiry is pruned before dispatch.
	if _, seen := w.liveReadSeen[id]; seen {
		return
	}
	w.liveReadSeen[id] = expires
	r := liveReadRequest{key: key, id: req.RequestID, login: req.Login, received: received, expires: expires}
	go w.completeLiveRead(ctx, r)
}

func (w *Worker) completeLiveRead(ctx context.Context, req liveReadRequest) {
	resolveFor := req.expires.Add(-liveReadLead).Sub(w.now())
	readCtx, cancel := context.WithTimeout(ctx, resolveFor)
	answer := w.resolveLiveRead(readCtx, req)
	cancel()
	if !w.now().Before(req.expires) || ctx.Err() != nil {
		return
	}
	result := w.makeLiveReadResult(ctx, req, answer)
	if !w.now().Before(req.expires) {
		return
	}
	item := storage.AtlasLiveRead{Result: result, ExpiresAt: req.expires, KeyID: req.key}
	if code := w.cfg.Store.AddAtlasLiveReadResults(ctx, w.cfg.Company, []storage.AtlasLiveRead{item}); code != equipment.OK {
		log.Printf("atlas event=live_read_enqueue_failed code=%s", code)
		return
	}
	if answer.device != "" {
		if code := w.cfg.Store.RecordCollectorRead(ctx, w.cfg.Company, answer.device, "Atlas"); code != equipment.OK {
			log.Printf("atlas event=live_read_receipt_failed code=%s", code)
		}
	}
}

func (w *Worker) makeLiveReadResult(ctx context.Context, req liveReadRequest, answer liveReadAnswer) atlassync.LiveReadResult {
	result := atlassync.LiveReadResult{RequestID: req.id, Status: atlassync.LiveReadNotFound}
	if answer.problem != "" {
		result.Status, result.ErrorCode = atlassync.LiveReadFailed, answer.problem
	} else if answer.device != "" {
		// ignored: Radio enrichment is optional in the Atlas session contract.
		links, _ := w.cfg.Store.PPPRadioLinks(ctx, w.cfg.Company, answer.device)
		// ignored: Missing signal is represented explicitly in the session.
		readings, _ := w.cfg.Store.RadioAPReadings(ctx, w.cfg.Company)
		session := atlassync.BuildLiveReadSession(answer.device, answer.row, answer.observed, links, readings)
		result.Status, result.Session = atlassync.LiveReadDone, &session
	}
	return result
}

func (w *Worker) resolveLiveRead(ctx context.Context, req liveReadRequest) liveReadAnswer {
	if ctx.Err() != nil {
		return liveReadAnswer{problem: readTimeout}
	}
	if w.cfg.LiveRead == nil {
		return liveReadAnswer{problem: readFailed}
	}
	targets, ok := w.liveReadTargets(ctx, req.login)
	if !ok {
		return liveReadAnswer{problem: readFailed}
	}
	ids := make([]string, 0, len(targets))
	for _, t := range targets {
		ids = append(ids, t.id)
	}
	for ctx.Err() == nil {
		reads, changed := w.cfg.LiveRead.PPPReads(w.cfg.Company, ids)
		if answer, ready := evaluateLiveRead(req, targets, reads); ready {
			return w.classifyLiveRead(ctx, answer)
		}
		w.cfg.LiveRead.RequestPPPReads(w.cfg.Company, ids, req.received)
		select {
		case <-ctx.Done():
		case <-changed:
		}
	}
	return liveReadAnswer{device: knownConcentrator(targets), problem: readTimeout}
}

func (w *Worker) classifyLiveRead(ctx context.Context, answer liveReadAnswer) liveReadAnswer {
	if answer.device == "" || answer.problem != "" {
		return answer
	}
	// ignored: The session snapshot also uses only the company-wide entries for MarkBlocked.
	catalog, _, _, code := w.cfg.Store.ReadPPPCatalog(ctx, w.cfg.Company, "")
	if code != equipment.OK {
		return liveReadAnswer{device: answer.device, problem: catalogGap}
	}
	rows := []equipment.PPRow{answer.row}
	pppoe.MarkBlocked(rows, catalog)
	answer.row = rows[0]
	return answer
}

func (w *Worker) liveReadTargets(ctx context.Context, login string) ([]liveReadTarget, bool) {
	state, code := w.cfg.Store.ReadEquipment(ctx, w.cfg.Company)
	if code != equipment.OK {
		return nil, false
	}
	var targets []liveReadTarget
	for _, d := range state.Devices {
		if d.Role == equipment.RoleConcentrator && d.TrashedAt == "" {
			targets = append(targets, w.liveReadCatalog(ctx, d.ID, login))
		}
	}
	sort.Slice(targets, func(i, j int) bool { return targets[i].id < targets[j].id })
	return targets, len(targets) > 0
}

func (w *Worker) liveReadCatalog(ctx context.Context, id, login string) liveReadTarget {
	entries, dates, limited, code := w.cfg.Store.ReadPPPCatalog(ctx, w.cfg.Company, id)
	t := liveReadTarget{id: id, complete: code == equipment.OK && !limited && dates[id] != ""}
	for i := range entries {
		e := &entries[i]
		if e.Name == login && e.Kind == "secret" && e.Service != "l2tp" {
			t.entry = e
			break
		}
	}
	return t
}

func evaluateLiveRead(req liveReadRequest, targets []liveReadTarget, reads map[string]pulse.PPPReading) (liveReadAnswer, bool) {
	var offline liveReadAnswer
	waiting, failed, incomplete := false, false, false
	for _, t := range targets {
		r := reads[t.id]
		if !r.Started.After(req.received) {
			waiting = true
			continue
		}
		if r.Failed || r.ObservedAt.Before(r.Started) {
			failed = true
			continue
		}
		if row, ok := activePPPRow(r.Rows, req.login); ok {
			return liveReadAnswer{device: t.id, row: row, observed: r.ObservedAt}, true
		}
		if t.entry != nil {
			offline = liveReadAnswer{device: t.id, row: offlinePPPRow(req.login, *t.entry, r.Rows), observed: r.ObservedAt}
		}
		incomplete = incomplete || !t.complete
	}
	switch {
	case offline.device != "":
		return offline, true
	case waiting:
		return liveReadAnswer{}, false
	case failed:
		return liveReadAnswer{device: knownConcentrator(targets), problem: readFailed}, true
	case incomplete:
		return liveReadAnswer{problem: catalogGap}, true
	default:
		return liveReadAnswer{}, true
	}
}

func activePPPRow(rows []equipment.PPRow, login string) (equipment.PPRow, bool) {
	for _, row := range rows {
		if row.Login == login && (row.State == "" || row.State == string(atlassync.SessionOnline)) {
			return row, true
		}
	}
	return equipment.PPRow{}, false
}

func offlinePPPRow(login string, entry equipment.PPPEntry, rows []equipment.PPRow) equipment.PPRow {
	row := equipment.PPRow{Login: login, State: string(atlassync.SessionOffline), Caller: entry.LastCaller}
	for _, candidate := range rows {
		if candidate.Login == login && candidate.State == row.State {
			row = candidate
			break
		}
	}
	row.Address = ""
	return row
}

func knownConcentrator(targets []liveReadTarget) string {
	for _, t := range targets {
		if t.entry != nil {
			return t.id
		}
	}
	return ""
}
