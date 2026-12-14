package storage

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"infradesktop/internal/modules/equipment"
)

const detectorRecentDrops = `SELECT h.id,h.device_id,h.login,h.connected_at,h.disconnected_at
	FROM session_history h WHERE h.kind='session' AND h.disconnected_at BETWEEN :from AND :now
	AND h.login<>'' AND h.session_key<>''
	AND NOT EXISTS(SELECT 1 FROM session_history gap WHERE gap.device_id=h.device_id AND gap.login='' AND gap.kind='gap'
		AND gap.connected_at<=h.disconnected_at AND gap.disconnected_at>=h.disconnected_at)
	AND NOT EXISTS(SELECT 1 FROM network_events gap WHERE gap.kind='NO_NETWORK' AND gap.started_at<=h.disconnected_at
		AND (gap.ended_at='' OR gap.ended_at>=h.disconnected_at))`

const detectorSessionID = `'session_history:'||h.id||':'||h.connected_at`

const pppDetectorWindow = time.Hour

func (r *detectorRound) loadClientDrops(ctx context.Context, tx *sql.Tx) error {
	gap, err := r.networkGap(ctx, tx, r.now)
	if err != nil || gap {
		return err
	}
	args := []any{sql.Named("from", equipment.PPTime(r.now.Add(-pppDetectorWindow))), sql.Named("now", equipment.PPTime(r.now)),
		sql.Named("scope", equipment.PPScope)}
	if err := r.loadAPParents(ctx, tx, args); err != nil {
		return err
	}
	const query = `WITH recent AS (` + detectorRecentDrops + `)
	SELECT h.device_id,h.login,h.disconnected_at,` + detectorSessionID + `
	FROM recent h
	WHERE NOT EXISTS(SELECT 1 FROM event_records grouped WHERE grouped.event_id=` + detectorSessionID + `
		AND grouped.parent_id IS NOT NULL)
	AND NOT EXISTS(SELECT 1 FROM session_collection_checkpoint checkpoint
		WHERE checkpoint.device_id=h.device_id AND checkpoint.gap_start<>'')`
	facts := make(detectorFacts)
	if err := detectorRows(ctx, tx, query, args[:2], func(rows *sql.Rows) error {
		var device, login, stamp, id string
		if err := rows.Scan(&device, &login, &stamp, &id); err != nil {
			return err
		}
		if r.parents[id] == "" {
			facts.record(clientFlapping, device, login, detectorTime(stamp), "Queda da sessão PPPoE registrada.")
		}
		return nil
	}); err != nil {
		return err
	}
	return r.evaluateClientDrops(ctx, tx, facts)
}

func (r *detectorRound) evaluateClientDrops(ctx context.Context, tx *sql.Tx, facts detectorFacts) error {
	r.evaluateFacts(clientFlapping, facts, pppDetectorWindow, pppDetectorWindow)
	if len(r.quiet) == 0 {
		return nil
	}
	var paused = map[string]bool{}
	const query = "SELECT device_id FROM session_collection_checkpoint WHERE gap_start<>''"
	if err := detectorRows(ctx, tx, query, nil, func(rows *sql.Rows) error {
		var id string
		if err := rows.Scan(&id); err != nil {
			return err
		}
		paused[id] = true
		return nil
	}); err != nil {
		return err
	}
	kept := r.quiet[:0]
	for _, key := range r.quiet {
		if key.kind != clientFlapping.kind || !paused[key.device] {
			kept = append(kept, key)
		}
	}
	r.quiet = kept
	return nil
}

const structuredRefusals = `SELECT device_id,login,at FROM ppp_log_reasons
	WHERE at BETWEEN :from AND :now AND lower(reason) IN ('authentication failed','authentication_failed','auth_failed')`

const detectorAuthQuery = `WITH structured AS MATERIALIZED (` + structuredRefusals + `),
	logged AS (
	SELECT device_id,substr(trim(message),6,length(trim(message))-27) AS login,at,last_at,repeat
	FROM device_log_lines WHERE last_at BETWEEN :from AND :now AND trim(message) LIKE 'user % authentication failed'
	AND instr(','||lower(replace(topics,' ',''))||',',',pppoe,')>0
	)
	SELECT device_id,login,at,at,1 FROM structured
	UNION ALL SELECT l.device_id,l.login,l.at,l.last_at,l.repeat FROM logged l
	WHERE NOT EXISTS(SELECT 1 FROM structured s WHERE s.device_id=l.device_id AND s.login=l.login
		AND s.at BETWEEN l.at AND l.last_at)`

func (r *detectorRound) loadPPPRefusals(ctx context.Context, tx *sql.Tx) error {
	args := []any{sql.Named("from", equipment.PPTime(r.now.Add(-pppDetectorWindow))), sql.Named("now", equipment.PPTime(r.now))}
	facts := make(detectorFacts)
	if err := detectorRows(ctx, tx, detectorAuthQuery, args, func(rows *sql.Rows) error {
		var device, login, first, last string
		var count int
		if err := rows.Scan(&device, &login, &first, &last, &count); err != nil {
			return err
		}
		r.recordRefusals(facts, device, strings.TrimSpace(login), detectorTime(first), detectorTime(last), count)
		return nil
	}); err != nil {
		return err
	}
	if err := r.closeAuthenticated(ctx, tx, facts); err != nil {
		return err
	}
	r.evaluateFacts(pppAuthRefused, facts, 10*time.Minute, pppDetectorWindow)
	return nil
}

func (r *detectorRound) recordRefusals(facts detectorFacts, device, login string, first, last time.Time, count int) {
	const summary = "Recusa de autenticação PPPoE registrada."
	if count < 2 || first.Equal(last) || first.Before(r.now.Add(-10*time.Minute)) {
		facts.record(pppAuthRefused, device, login, last, summary)
		return
	}
	// The coalesced log supplies two timestamps and a count. Use the earliest
	// timestamp for opening and the last for recurrence and episode expiry.
	facts.record(pppAuthRefused, device, login, first, summary)
	for i := 1; i < min(count, 3); i++ {
		facts.record(pppAuthRefused, device, login, last, summary)
	}
}

func (r *detectorRound) closeAuthenticated(ctx context.Context, tx *sql.Tx, facts detectorFacts) error {
	keys := map[detectorKey]time.Time{}
	from := r.now.Add(-10 * time.Minute)
	for k, e := range r.open {
		if k.kind == pppAuthRefused.kind {
			keys[k] = e.last
		}
	}
	for k, proof := range facts {
		// ignored: The time of an open episode already comes from the first loop.
		if _, opened := r.open[k]; !opened && len(proof) >= 3 {
			keys[k] = from
		}
	}
	for k, after := range keys {
		if err := r.markAuthentication(ctx, tx, k, after, facts); err != nil {
			return err
		}
	}
	return nil
}

func (r *detectorRound) markAuthentication(ctx context.Context, tx *sql.Tx, k detectorKey, after time.Time, facts detectorFacts) error {
	const query = `SELECT COALESCE(MAX(connected_at),'') FROM session_history WHERE device_id=? AND login=?
		AND kind='session' AND connected_at>? AND connected_at<=?`
	var stamp string
	if err := tx.QueryRowContext(ctx, query, k.device, k.subject, equipment.PPTime(after), equipment.PPTime(r.now)).Scan(&stamp); err != nil {
		return err
	}
	if stamp == "" {
		return nil
	}
	at := detectorTime(stamp)
	if e, open := r.open[k]; open && at.After(e.last) {
		r.add(detectorSignal{rule: pppAuthRefused, device: k.device, subject: k.subject, last: at, clear: true})
		delete(facts, k)
		return nil
	}
	proof := facts[k]
	filtered := proof[:0]
	for _, v := range proof {
		if v.at.After(at) {
			filtered = append(filtered, v)
		}
	}
	if len(filtered) == 0 {
		delete(facts, k)
	} else {
		facts[k] = filtered
	}
	return nil
}
