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
	Ready(installation, company string, wrapped []byte) bool
	VerifyCredential(installation, company, id string, revision uint64, body, wrapped []byte) bool
	VerifyConfig(installation, company, id string, body, wrapped []byte) bool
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
	return s.CollectorCompanySnapshot(ctx, vault, "")
}

func (s *Store) CollectorCompanySnapshot(ctx context.Context, vault CompanyKeyExporter, profile string) (*CollectorSnapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	dir, err := os.MkdirTemp("/dev/shm", "infranet-collector-snapshot-")
	if err != nil {
		return nil, err
	}
	out := &CollectorSnapshot{Directory: dir, Files: []string{collectorCatalog}}
	if err = s.snapshotDatabases(ctx, out, vault, profile); err != nil {
		return nil, errors.Join(err, out.Close())
	}
	return out, nil
}

func (sn *CollectorSnapshot) Close() error {
	sn.ClearKeys()
	return os.RemoveAll(sn.Directory)
}

func (sn *CollectorSnapshot) ClearKeys() {
	for i := range sn.Keys {
		clear(sn.Keys[i].Key)
	}
	sn.Keys = nil
}

func (s *Store) snapshotDatabases(ctx context.Context, out *CollectorSnapshot, vault CompanyKeyExporter, profile string) error {
	st, err := load(ctx, s.db)
	if err != nil {
		return err
	}
	if st.Account == nil {
		return errors.New("collector migration needs an account")
	}
	catalog := filepath.Join(out.Directory, collectorCatalog)
	if err = snapshotSQLite(ctx, s.db, catalog); err != nil {
		return err
	}
	if profile != "" {
		if profile != st.Account.Profile {
			return errors.New("collector company changed before the export")
		}
		if err = scopeCollectorCatalog(ctx, catalog, profile); err != nil {
			return err
		}
	}
	if err = os.Mkdir(filepath.Join(out.Directory, "companies"), 0700); err != nil {
		return err
	}
	for _, c := range st.Companies {
		if profile != "" && c.ID != profile {
			continue
		}
		if err = s.snapshotCompany(ctx, out, c.ID, vault); err != nil {
			return err
		}
	}
	return syncDir(out.Directory)
}

func scopeCollectorCatalog(ctx context.Context, catalog, profile string) error {
	db, err := openPrivateDB(catalog, false)
	if err != nil {
		return err
	}
	defer db.Close()
	// ignored: enabling secure deletion returns no result rows.
	if _, err = db.ExecContext(ctx, "PRAGMA secure_delete=ON"); err != nil {
		return err
	}
	if err = filterCollectorCatalog(ctx, db, profile); err != nil {
		return err
	}
	// ignored: VACUUM compacts the scoped copy and returns no result rows.
	_, err = db.ExecContext(ctx, "VACUUM")
	return err
}

func filterCollectorCatalog(ctx context.Context, db *sql.DB, profile string) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// ignored: mutations to the export copy do not need affected row counts.
	if _, err = tx.ExecContext(ctx, "DELETE FROM unit_intents WHERE id<>?; DELETE FROM companies WHERE id<>?;", profile, profile); err != nil {
		return err
	}
	// ignored: the destination issues its own grants and operator access.
	if _, err = tx.ExecContext(ctx, "DELETE FROM grants; DELETE FROM collector_access;"); err != nil {
		return err
	}
	return tx.Commit()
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
