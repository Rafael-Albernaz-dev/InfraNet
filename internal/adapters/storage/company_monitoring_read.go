package storage

import (
	"context"
	"database/sql"
	"os"
	"sync/atomic"
	"time"

	"infradesktop/internal/modules/equipment"
)

const monitoringReadTimeout = 450 * time.Millisecond

type companyMonitoringReader struct {
	path   string
	info   os.FileInfo
	db     *sql.DB
	closed atomic.Bool
}

type monitoringQuery struct{ queryer }

func newCompanyMonitoringReader(path string, info os.FileInfo) (*companyMonitoringReader, error) {
	db, err := openReadOnlyCompanyDBWithTimeout(path, monitoringReadTimeout.Milliseconds())
	if err != nil {
		return nil, err
	}
	return &companyMonitoringReader{path: path, info: info, db: db}, nil
}

func (r *companyMonitoringReader) close() error {
	r.closed.Store(true)
	return r.db.Close()
}

func (r *companyMonitoringReader) validFile() bool {
	return verifyOpenFile(r.path, r.info) == nil
}

func readMonitoring[T any](ctx context.Context, s *Store, company string, empty T,
	read func(context.Context, monitoringQuery) (T, equipment.Code),
) (T, equipment.Code) {
	ctx, cancel := context.WithTimeout(ctx, monitoringReadTimeout)
	defer cancel()
	state := s.findCompanyIO(ctx, company)
	if state == nil {
		if ctx.Err() != nil {
			return empty, equipment.Unavailable
		}
		return empty, equipment.Changed
	}
	r := state.reader
	if r.closed.Load() || state.owner.activeIO.Load() != state {
		return empty, equipment.Changed
	}
	if !r.validFile() {
		return empty, equipment.Unavailable
	}
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		if r.closed.Load() || state.owner.activeIO.Load() != state {
			return empty, equipment.Changed
		}
		return empty, equipment.Unavailable
	}
	defer tx.Rollback()
	out, code := read(ctx, monitoringQuery{tx})
	if r.closed.Load() || state.owner.activeIO.Load() != state {
		return empty, equipment.Changed
	}
	if ctx.Err() != nil || !r.validFile() {
		return empty, equipment.Unavailable
	}
	return out, code
}
