package storage

import (
	"database/sql"
	"log"
	"os"
	"time"
)

// The root store serializes company opens and retains only the file identity.
// Each caller still owns a separate connection and revalidates the schema and account.
func (s *Store) openVerifiedUnit(id string) (*sql.DB, os.FileInfo, error) {
	start := time.Now()
	path, err := s.unitPath(id)
	if err != nil {
		return nil, nil, err
	}
	db, info, err := openPrivateDBWithIdentity(path, privateDBOpen{memoryTemp: true})
	if err != nil {
		return nil, nil, err
	}
	opened := time.Now()
	fail := func(err error) (*sql.DB, os.FileInfo, error) {
		db.Close()
		return nil, nil, err
	}
	previous := s.checkedUnits[path]
	reused := previous != nil && os.SameFile(previous, info)
	if !reused {
		s.observe("company-quick-check")
		if err = checkUnitIntegrity(db); err != nil {
			return fail(err)
		}
	}
	checked := time.Now()
	if err = s.validateUnitIdentity(db, id); err != nil {
		return fail(err)
	}
	validated := time.Now()
	// ignored: Exec has no result rows to consume.
	if _, err = db.Exec("PRAGMA journal_mode=WAL"); err != nil {
		return fail(err)
	}
	if err = verifyOpenFile(path, info); err != nil {
		return fail(err)
	}
	if s.checkedUnits == nil {
		s.checkedUnits = make(map[string]os.FileInfo)
	}
	s.checkedUnits[path] = info
	if s.collector {
		log.Printf("collector company database opened open=%s quick_check=%s reused=%t identity=%s wal_and_path=%s",
			opened.Sub(start), checked.Sub(opened), reused, validated.Sub(checked), time.Since(validated))
	}
	return db, info, nil
}
