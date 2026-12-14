package storage

import (
	"context"
	"database/sql"
	"errors"
	"maps"
	"slices"

	"infradesktop/internal/modules/equipment"
)

func (s *Store) flushCompanyWrites(batch *companyBatch) error {
	requests := batch.take()
	if len(requests) == 0 {
		return nil
	}
	results := make([]companyWriteResult, len(requests))
	err := s.commitCompanyWrites(requests, results)
	batch.finished()
	for i, request := range requests {
		if err != nil && (results[i].code == "" || results[i].code == equipment.OK) {
			results[i] = companyWriteResult{code: equipment.Unavailable, err: err}
		}
		request.done <- results[i]
	}
	return err
}

func (s *Store) commitCompanyWrites(requests []companyWrite, results []companyWriteResult) error {
	if err := s.checkActive(); err != nil {
		return err
	}
	// Admission has its own deadline. Once queued, the requests belong to the
	// company writer and must survive cancellation of the producing cycle.
	ctx := context.Background()
	tx, err := s.unit.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	presence := s.presenceCache
	pulseGC, samplePrune, clean := s.lastPulseGC, s.lastSamplePrune, s.eventsClean
	if slices.ContainsFunc(requests, func(request companyWrite) bool { return request.presence }) {
		s.presenceCache = maps.Clone(presence)
	}
	shared := &companyWriteTx{Tx: tx, statements: make(map[string]*sql.Stmt)}
	shared.preloadTargets(ctx, requests)
	if err = s.runCompanyWrites(ctx, shared, requests, results); err == nil {
		s.observe("before-pppoe-commit")
		err = tx.Commit()
	}
	if err != nil {
		s.presenceCache, s.lastPulseGC, s.lastSamplePrune, s.eventsClean = presence, pulseGC, samplePrune, clean
		return err
	}
	s.observe("pp-phase-commit-end")
	return nil
}

func (s *Store) runCompanyWrites(ctx context.Context, tx *companyWriteTx, requests []companyWrite, results []companyWriteResult) error {
	// A successful request uses both statements, so compile them once per batch.
	begin, err := tx.PrepareContext(ctx, "SAVEPOINT company_request")
	if err != nil {
		return err
	}
	defer begin.Close()
	release, err := tx.PrepareContext(ctx, "RELEASE company_request")
	if err != nil {
		return err
	}
	defer release.Close()
	for i, request := range requests {
		if err := s.runCompanyWrite(ctx, tx, request, &results[i], begin, release); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) runCompanyWrite(ctx context.Context, tx *companyWriteTx, request companyWrite,
	result *companyWriteResult, begin, release *sql.Stmt,
) error {
	// Each request retains its original all-or-nothing boundary inside the batch.
	// ignored: transaction control has no result rows.
	if _, err := begin.ExecContext(ctx); err != nil {
		return err
	}
	pulseGC, samplePrune := s.lastPulseGC, s.lastSamplePrune
	*result = request.run(ctx, s, tx)
	if result.code != equipment.OK {
		s.lastPulseGC, s.lastSamplePrune = pulseGC, samplePrune
		// ignored: transaction control has no result rows.
		if _, err := tx.ExecContext(ctx, "ROLLBACK TO company_request"); err != nil {
			return errors.Join(result.err, err)
		}
	}
	// ignored: transaction control has no result rows.
	_, err := release.ExecContext(ctx)
	return err
}
