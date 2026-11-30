package storage

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"

	"infradesktop/internal/modules/access"
)

const collectorCatalog = "infradesktop.db"

type CompanyKeyExporter interface {
	ExportCompanyKey(installation, company string, wrapped []byte) ([]byte, string, error)
}

type CompanyKeyImporter interface {
	ImportCompanyKey(installation, company, keyID string, key []byte) ([]byte, error)
}

type CollectorCompanyKey struct {
	Company, KeyID string
	Key            []byte
}

type CollectorSnapshot struct {
	Directory string
	Files     []string
	Keys      []CollectorCompanyKey
}

func (s *Store) CollectorSnapshot(ctx context.Context, vault CompanyKeyExporter) (*CollectorSnapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	dir, err := os.MkdirTemp(s.dir, "collector-backup-")
	if err != nil {
		return nil, err
	}
	out := &CollectorSnapshot{Directory: dir, Files: []string{collectorCatalog}}
	if err = s.snapshotDatabases(ctx, out, vault); err != nil {
		out.ClearKeys()
		return nil, err
	}
	return out, nil
}

func (sn *CollectorSnapshot) ClearKeys() {
	for i := range sn.Keys {
		clear(sn.Keys[i].Key)
	}
	sn.Keys = nil
}

func (s *Store) snapshotDatabases(ctx context.Context, out *CollectorSnapshot, vault CompanyKeyExporter) error {
	st, err := load(ctx, s.db)
	if err != nil {
		return err
	}
	if st.Account == nil {
		return errors.New("collector migration needs an account")
	}
	if err = snapshotSQLite(ctx, s.db, filepath.Join(out.Directory, collectorCatalog)); err != nil {
		return err
	}
	if err = os.Mkdir(filepath.Join(out.Directory, "companies"), 0700); err != nil {
		return err
	}
	for _, c := range st.Companies {
		if err = s.snapshotCompany(ctx, out, c.ID, vault); err != nil {
			return err
		}
	}
	return syncDir(out.Directory)
}

func (s *Store) snapshotCompany(ctx context.Context, out *CollectorSnapshot, company string, vault CompanyKeyExporter) error {
	db, err := s.openUnit(company)
	if err != nil {
		return err
	}
	defer db.Close()
	file := filepath.Join("companies", company+".db")
	if err = snapshotSQLite(ctx, db, filepath.Join(out.Directory, file)); err != nil {
		return err
	}
	out.Files = append(out.Files, file)
	var envelope []byte
	err = db.QueryRowContext(ctx, "SELECT envelope FROM vault_key WHERE singleton=1").Scan(&envelope)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	key, keyID, err := vault.ExportCompanyKey(s.installation, company, envelope)
	if err != nil {
		return err
	}
	out.Keys = append(out.Keys, CollectorCompanyKey{Company: company, KeyID: keyID, Key: key})
	return nil
}

func snapshotSQLite(ctx context.Context, db *sql.DB, target string) error {
	f, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	// ignored: VACUUM writes a new database and does not return row IDs.
	if _, err = db.ExecContext(ctx, "VACUUM INTO ?", target); err != nil {
		return err
	}
	copyDB, err := openPrivateDB(target, false)
	if err != nil {
		return err
	}
	var check string
	err = copyDB.QueryRowContext(ctx, "PRAGMA quick_check").Scan(&check)
	if err == nil && check != "ok" {
		err = errors.New("invalid collector backup")
	}
	return errors.Join(err, copyDB.Close())
}

func (s *Store) CollectorEmpty(ctx context.Context) bool {
	st, code := s.Read(ctx)
	return code == access.OK && st.Account == nil && len(st.Companies) == 0
}

func (s *Store) BackupEmptyCollector(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, err := load(ctx, s.db)
	if err != nil || st.Account != nil || len(st.Companies) > 0 {
		return errors.New("collector already contains data")
	}
	dir, err := os.MkdirTemp(s.dir, "collector-backup-")
	if err != nil {
		return err
	}
	if err = snapshotSQLite(ctx, s.db, filepath.Join(dir, collectorCatalog)); err != nil {
		return err
	}
	return syncDir(dir)
}
