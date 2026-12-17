// Package storage owns durable state. No UI or account core opens SQLite.
package storage

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"infradesktop/internal/modules/access"
	"log"
	_ "modernc.org/sqlite"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"
)

//go:embed migrations/*.sql migrations/company/*.sql
var migrations embed.FS

type cachedPresence struct {
	address          string
	state            string
	savedAt          int64
	pingBucket       int64
	pingSuccess      bool
	hasPing          bool
	seriesPingBucket int64
	hasSeriesPing    bool
}

type Store struct {
	collector                 bool
	pinnedCompany             bool
	closed                    bool
	activeIO                  atomic.Pointer[companyIO]
	collectorIO               sync.Map
	db                        *sql.DB
	lock                      *os.File
	mu                        *sync.Mutex
	dir, installation, unitID string
	unit                      *sql.DB
	companyUnits              map[string]*Store
	checkedUnits              map[string]os.FileInfo
	pppReads                  pppReadCache
	unitInfo                  os.FileInfo
	checkpoint                func(string)
	now                       func() time.Time
	equipSeq                  *atomic.Uint64
	pppoeSeq                  *atomic.Uint64
	presenceCache             map[string]cachedPresence
	lastPulseGC               time.Time
	lastSamplePrune           time.Time
	eventsClean               bool
	atlasWake                 chan struct{}
	atlasLinkChanged          chan struct{}
}
type queryer interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func Open(dir string) (*Store, error) { return openStore(dir, nil) }

func openStore(dir string, checkpoint func(string)) (*Store, error) {
	return openStoreMode(dir, checkpoint, false)
}

func openStoreMode(dir string, checkpoint func(string), collector bool) (*Store, error) {
	start := time.Now()
	if !filepath.IsAbs(dir) || filepath.Clean(dir) != dir {
		return nil, errors.New("invalid state path")
	}
	if e := ownedPrivate(dir, true); e != nil {
		return nil, e
	}
	lock, e := lockState(dir)
	if e != nil {
		return nil, e
	}
	transfer := false
	defer func() {
		if !transfer {
			lock.Close()
		}
	}()
	path := filepath.Join(dir, "infradesktop.db")
	if e := ownedPrivate(path, false); e != nil && !errors.Is(e, os.ErrNotExist) {
		return nil, e
	}
	_, statErr := os.Lstat(path)
	db, e := openPrivateDB(path, errors.Is(statErr, os.ErrNotExist))
	if e != nil {
		return nil, e
	}
	fail := func(err error) (*Store, error) { db.Close(); return nil, err }
	if e = prepareGlobalDB(db, dir, collector, start); e != nil {
		return fail(e)
	}
	s := &Store{mu: new(sync.Mutex), db: db, lock: lock, dir: dir, checkpoint: checkpoint, collector: collector,
		atlasWake: make(chan struct{}, 1),
		equipSeq:  nextEquipModSeq(), pppoeSeq: nextEquipModSeq()}
	if e = s.initializeStore(); e != nil {
		return fail(e)
	}
	transfer = true
	return s, nil
}

func prepareGlobalDB(db *sql.DB, dir string, collector bool, start time.Time) error {
	// ignored: Exec has no result rows to consume.
	if _, e := db.Exec("PRAGMA journal_mode=WAL"); e != nil {
		return e
	}
	opened := time.Now()
	var check string
	if e := db.QueryRow("PRAGMA quick_check").Scan(&check); e != nil || check != "ok" {
		return errors.New("invalid database")
	}
	checked := time.Now()
	if e := backupBeforeSplit(db, dir); e != nil {
		return e
	}
	if e := migrateStore(db); e != nil {
		return e
	}
	if collector {
		log.Printf("collector global database opened open_and_wal=%s quick_check=%s prepare=%s",
			opened.Sub(start), checked.Sub(opened), time.Since(checked))
	}
	return nil
}
func (s *Store) initializeStore() error {
	s.observe("global-migrated")
	if e := s.db.QueryRow("SELECT identity FROM installation WHERE id=1").Scan(&s.installation); e != nil {
		return e
	}
	if e := s.reconcile(); e != nil {
		return e
	}
	st, c := s.Read(context.Background())
	if c != access.OK {
		return errors.New("invalid account state")
	}
	if st.Account == nil || st.Account.Profile == "" {
		return nil
	}
	unit, info, err := s.openVerifiedUnit(st.Account.Profile)
	if err != nil {
		return err
	}
	state, err := s.prepareCompanyIO(st.Account.Profile, info)
	if err != nil {
		unit.Close()
		return err
	}
	s.unit, s.unitID, s.unitInfo = unit, st.Account.Profile, info
	s.activeIO.Store(state)
	return nil
}

func migrateStore(db *sql.DB) error {
	tx, e := db.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	// ignored: schema creation has no result rows to consume.
	if _, e = tx.Exec("CREATE TABLE IF NOT EXISTS schema_migrations(version INTEGER PRIMARY KEY, checksum TEXT NOT NULL)"); e != nil {
		return e
	}
	if e = migrateGlobal(tx); e != nil {
		return e
	}
	return tx.Commit()
}

func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.db == nil {
		return nil
	}
	err := errors.Join(s.closeCompanyUnits(), s.closeCompanyIO())
	if s.unit != nil {
		err = errors.Join(err, s.unit.Close())
	}
	err = errors.Join(err, s.db.Close(), s.lock.Close())
	s.unit = nil
	s.closed = true
	return err
}
func (s *Store) Read(ctx context.Context) (access.State, access.Code) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db == nil || s.checkActive() != nil {
		return access.State{}, access.Unavailable
	}
	tx, e := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if e != nil {
		return access.State{}, access.Unavailable
	}
	defer tx.Rollback()
	st, e := load(ctx, tx)
	if e != nil {
		return access.State{}, access.Unavailable
	}
	if e = tx.Commit(); e != nil {
		return access.State{}, access.Unavailable
	}
	return st, access.OK
}
func (s *Store) Update(ctx context.Context, fn func(*access.State) access.Code) access.Code {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db == nil || s.checkActive() != nil {
		return access.Unavailable
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return access.Unavailable
	}
	defer tx.Rollback()
	st, err := load(ctx, tx)
	if err != nil {
		return access.Unavailable
	}
	if code := fn(&st); code != access.OK {
		return code
	}
	additions, err := catalogAdditions(ctx, tx, st.Companies)
	if err != nil {
		return access.Unavailable
	}
	tx, err = s.prepareCatalogAdditions(ctx, tx, additions)
	if err != nil {
		return access.Unavailable
	}
	defer tx.Rollback()
	candidate, info, target, err := s.catalogCandidate(st)
	if err != nil {
		return access.Unavailable
	}
	if candidate != nil {
		defer func() {
			if candidate != s.unit {
				candidate.Close()
			}
		}()
	}
	return s.commitAccessUpdate(ctx, tx, st, candidate, target, info)
}

func (s *Store) commitAccessUpdate(ctx context.Context, tx *sql.Tx, st access.State, candidate *sql.DB,
	target string, info os.FileInfo,
) access.Code {
	if err := persistAccessState(ctx, tx, st); err != nil {
		return access.Unavailable
	}
	s.observe("before-catalog-commit")
	var state *companyIO
	if target != s.unitID {
		var err error
		state, err = s.prepareCompanyIO(target, info)
		if err != nil {
			return access.Unavailable
		}
	}
	if err := tx.Commit(); err != nil {
		if state != nil {
			state.reader.close()
		}
		return access.Unavailable
	}
	s.observe("catalog-committed")
	if target != s.unitID {
		s.replaceActiveUnit(candidate, target, info, state)
	}
	return access.OK
}
func (s *Store) Diagnostics() (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db == nil {
		return "", sql.ErrConnDone
	}
	var mode string
	var fk, busy int
	if e := s.db.QueryRow("PRAGMA journal_mode").Scan(&mode); e != nil {
		return "", e
	}
	if e := s.db.QueryRow("PRAGMA foreign_keys").Scan(&fk); e != nil {
		return "", e
	}
	if e := s.db.QueryRow("PRAGMA busy_timeout").Scan(&busy); e != nil {
		return "", e
	}
	return fmt.Sprintf("journal=%s foreign_keys=%d busy_timeout=%d pool=%d", mode, fk, busy, s.db.Stats().MaxOpenConnections), nil
}
