package storage

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"fmt"
	"time"

	"infradesktop/internal/modules/equipment"
)

type detectorRule struct {
	kind, eventType, subjectKind, reason string
}

var (
	portFlapping   = detectorRule{"PORT_FLAPPING", "port.flapping", "port", "A porta perdeu o link várias vezes em dez minutos."}
	highLatency    = detectorRule{"LATENCY_HIGH", "latency.high", "", "A latência média passou de 150 ms em cinco minutos."}
	packetLoss     = detectorRule{"PACKET_LOSS", "packet.loss", "", "Mais de 20% dos pacotes foram perdidos em cinco minutos."}
	emptySector    = detectorRule{"SECTOR_EMPTY", "sector.empty", "", "Duas leituras confirmaram que o setor ficou sem clientes."}
	fullAP         = detectorRule{"AP_FULL", "ap.full", "", "O painel atingiu o limite de ocupação por cinco minutos."}
	clientFlapping = detectorRule{"CLIENT_FLAPPING", "client.flapping", "client", "O cliente caiu várias vezes em uma hora."}
	pppAuthRefused = detectorRule{"PPP_AUTH_REFUSED", "ppp.auth_refused", "client",
		"O mesmo login teve pelo menos três recusas PPPoE em dez minutos."}
	highCPU       = detectorRule{"CPU_HIGH", "cpu.high", "", "A carga total de CPU passou de 90% por cinco minutos."}
	configChanged = detectorRule{"CONFIG_CHANGED", "config.changed", "", "Duas versões salvas têm diferenças de configuração."}
)

type detectorKey struct {
	kind, device, subject string
}

type detectorProof struct {
	at      time.Time
	summary string
}

type detectorSignal struct {
	rule                      detectorRule
	device, subject, instance string
	first, last               time.Time
	count                     int
	raise, clear, point       bool
	proof                     []detectorProof
}

func (v detectorSignal) key() detectorKey { return detectorKey{v.rule.kind, v.device, v.subject} }

type detectorEpisode struct {
	id              string
	start, last     time.Time
	count, revision int
}

type detectorRound struct {
	now     time.Time
	open    map[detectorKey]detectorEpisode
	signals []detectorSignal
	parents map[string]string
	quiet   []detectorKey
}

func (s *Store) RunEventDetectors(ctx context.Context, company string, now time.Time) equipment.Code {
	if now.IsZero() {
		return equipment.Invalid
	}
	path, code := s.resolveCompanyReadPath(ctx, company)
	if code != equipment.OK {
		return code
	}
	round, err := readDetectorRound(ctx, path, now.UTC())
	if err != nil {
		return equipment.Unavailable
	}
	if len(round.signals) == 0 && len(round.parents) == 0 && len(round.quiet) == 0 {
		return equipment.OK
	}
	return s.ppWrite(ctx, company, func(tx *sql.Tx) equipment.Code {
		if err := round.persist(ctx, tx); err != nil {
			return equipment.Unavailable
		}
		return equipment.OK
	})
}

func readDetectorRound(ctx context.Context, path string, now time.Time) (*detectorRound, error) {
	db, err := openReadOnlyCompanyDB(path)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	round := &detectorRound{now: now, open: make(map[detectorKey]detectorEpisode), parents: make(map[string]string)}
	for _, load := range []func(context.Context, *sql.Tx) error{
		round.loadOpen, round.loadPorts, round.loadMetrics, round.loadAPs, round.loadBurstParents,
		round.loadClientDrops, round.loadPPPRefusals, round.loadConfigChanges,
	} {
		if err := load(ctx, tx); err != nil {
			return nil, err
		}
	}
	return round, nil
}

func (r *detectorRound) loadOpen(ctx context.Context, tx *sql.Tx) error {
	const query = `SELECT legacy_kind,device_id,subject,event_id,started_at,last_seen_at,count,revision
		FROM event_records WHERE state='open' AND source_key LIKE 'detector:%'
		AND legacy_kind IN ('PORT_FLAPPING','LATENCY_HIGH','PACKET_LOSS','SECTOR_EMPTY',
			'AP_FULL','CLIENT_FLAPPING','PPP_AUTH_REFUSED','CPU_HIGH')`
	return detectorRows(ctx, tx, query, nil, func(rows *sql.Rows) error {
		var k detectorKey
		var e detectorEpisode
		var first, last string
		if err := rows.Scan(&k.kind, &k.device, &k.subject, &e.id, &first, &last, &e.count, &e.revision); err != nil {
			return err
		}
		e.start, e.last = detectorTime(first), detectorTime(last)
		r.open[k] = e
		return nil
	})
}

func detectorRows(ctx context.Context, tx *sql.Tx, query string, args []any, scan func(*sql.Rows) error) error {
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := scan(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

func detectorTime(value string) time.Time {
	// ignored: An invalid persisted timestamp cannot supply detector evidence.
	at, _ := time.Parse(time.RFC3339Nano, value)
	return at
}

func (r *detectorRound) add(v detectorSignal) {
	e, open := r.open[v.key()]
	switch {
	case v.point, !open && v.raise:
		r.signals = append(r.signals, v)
	case open && (v.clear || v.last.After(e.last)):
		r.signals = append(r.signals, v)
	}
}

func (r *detectorRound) closeQuiet(rule detectorRule, quiet time.Duration, seen map[detectorKey]bool) {
	for k, e := range r.open {
		if k.kind == rule.kind && !seen[k] && !r.now.Before(e.last.Add(quiet)) {
			r.quiet = append(r.quiet, k)
		}
	}
}

func detectorEventID(v detectorSignal) string {
	if v.rule == configChanged {
		return "detector:config:" + v.instance
	}
	key := fmt.Sprintf("%s\x00%s\x00%s\x00%s\x00%s", v.rule.kind, v.device, v.subject, v.instance, equipment.PPTime(v.first))
	return fmt.Sprintf("detector:%x", sha256.Sum256([]byte(key)))
}

func (s *Store) MaintainEventDetectors(ctx context.Context, active func(context.Context) (string, bool)) {
	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			timer.Reset(10 * time.Second)
			if company, ok := active(ctx); ok {
				s.RunEventDetectors(ctx, company, time.Now())
			}
		}
	}
}
