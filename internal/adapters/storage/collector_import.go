package storage

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"infradesktop/internal/modules/access"
)

const collectorStatePointer = "collector-current"

func OpenCollector(root string) (*Store, error) {
	dir, err := currentCollectorDirectory(root)
	if err != nil {
		return nil, err
	}
	return openStoreMode(dir, nil, true)
}

func currentCollectorDirectory(root string) (string, error) {
	path := filepath.Join(root, collectorStatePointer)
	if err := ownedPrivate(path, false); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return root, nil
		}
		return "", err
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	name := string(content)
	if !strings.HasPrefix(name, "collector-import-") || filepath.Base(name) != name || len(name) > 80 {
		return "", errors.New("invalid collector state pointer")
	}
	return filepath.Join(root, name), nil
}

func (s *Store) PromoteCollector(ctx context.Context, dir string, vault CompanyKeyImporter,
	keys []CollectorCompanyKey, machine access.Machine, beforePublish func() error,
) error {
	if err := validateCollectorCatalog(ctx, dir); err != nil {
		return err
	}
	staged, err := Open(dir)
	if err != nil {
		return err
	}
	adopted := false
	defer func() {
		if !adopted {
			staged.Close()
		}
	}()
	if err = staged.prepareCollector(ctx, vault, keys, machine); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	st, err := load(ctx, s.db)
	if err != nil || st.Account != nil || len(st.Companies) != 0 || filepath.Dir(dir) != s.dir {
		return errors.New("collector already contains data")
	}
	if beforePublish != nil {
		if err := beforePublish(); err != nil {
			return err
		}
	}
	if err = publishCollectorDirectory(s.dir, filepath.Base(dir)); err != nil {
		return err
	}
	s.adoptCollector(staged)
	adopted = true
	return nil
}

func (s *Store) prepareCollector(ctx context.Context, vault CompanyKeyImporter, keys []CollectorCompanyKey, machine access.Machine) error {
	code := s.Update(ctx, func(st *access.State) access.Code {
		if st.Account == nil || len(st.Users) != 0 || len(st.Machines) != 0 {
			return access.Invalid
		}
		st.Grants = nil
		st.CollectionPaused = false
		st.PausedCompanies = nil
		st.Machines = []access.Machine{machine}
		return access.OK
	})
	if code != access.OK {
		return errors.New("invalid migrated account")
	}
	st, code := s.Read(ctx)
	if code != access.OK {
		return errors.New("migrated account unavailable")
	}
	byCompany := make(map[string]CollectorCompanyKey, len(keys))
	for _, key := range keys {
		// ignored: only duplicate membership is relevant.
		if _, duplicate := byCompany[key.Company]; duplicate {
			return errors.New("duplicate transferred company key")
		}
		byCompany[key.Company] = key
	}
	for _, company := range st.Companies {
		key, provided := byCompany[company.ID]
		if err := s.rewrapCollectorCompany(ctx, company.ID, vault, key, provided); err != nil {
			return err
		}
		delete(byCompany, company.ID)
	}
	if len(byCompany) != 0 {
		return errors.New("unexpected transferred company key")
	}
	return nil
}

func (s *Store) rewrapCollectorCompany(
	ctx context.Context, company string, vault CompanyKeyImporter, key CollectorCompanyKey, provided bool,
) error {
	db, err := s.openUnit(company)
	if err != nil {
		return err
	}
	defer db.Close()
	var envelope []byte
	err = db.QueryRowContext(ctx, "SELECT envelope FROM vault_key WHERE singleton=1").Scan(&envelope)
	if errors.Is(err, sql.ErrNoRows) && !provided {
		return verifyMigratedVault(ctx, db, vault, s.installation, company, nil)
	}
	if err != nil || !provided {
		return errors.New("missing transferred company key or envelope")
	}
	wrapped, err := vault.ImportCompanyKey(s.installation, company, key.KeyID, key.Key)
	if err != nil {
		return err
	}
	if err := verifyMigratedVault(ctx, db, vault, s.installation, company, wrapped); err != nil {
		return err
	}
	// ignored: the existing singleton row was verified above.
	_, err = db.ExecContext(ctx, "UPDATE vault_key SET envelope=? WHERE singleton=1", wrapped)
	return err
}

func publishCollectorDirectory(root, name string) error {
	f, err := os.CreateTemp(root, ".collector-current-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	// ignored: os.File reports a short write as an error.
	_, err = f.WriteString(name)
	if err == nil {
		err = f.Sync()
	}
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	if err = os.Rename(f.Name(), filepath.Join(root, collectorStatePointer)); err != nil {
		return err
	}
	// Once the pointer is published it is the active state, even if fsync fails.
	// ignored: caller must keep the current in-memory handle aligned with the pointer.
	_ = syncDir(root)
	return nil
}

func (s *Store) adoptCollector(staged *Store) {
	err := errors.Join(s.closeCompanyUnits(), s.closeCompanyIO())
	if s.unit != nil {
		err = errors.Join(err, s.unit.Close())
	}
	if err != nil {
		log.Printf("closing previous collector state: %v", err)
	}
	s.db.Close()
	s.lock.Close()
	s.db, s.lock, s.dir = staged.db, staged.lock, staged.dir
	s.installation, s.unitID = staged.installation, staged.unitID
	s.unit, s.unitInfo = staged.unit, staged.unitInfo
	state := staged.activeIO.Swap(nil)
	if state != nil {
		state.owner = s
	}
	s.activeIO.Store(state)
	s.checkedUnits = staged.checkedUnits
	s.presenceCache = nil
	s.lastPulseGC = time.Time{}
	s.lastSamplePrune = time.Time{}
	s.eventsClean = false
	s.bumpEquipSeq()
	s.bumpPPPoESeq()
}

// CollectorMigrationPublished confirms the original computer and company in a published import.
func (s *Store) CollectorMigrationPublished(ctx context.Context, machine, company string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !strings.HasPrefix(filepath.Base(s.dir), "collector-import-") || !access.ValidCompanyID(company) {
		return false
	}
	current, err := load(ctx, s.db)
	if err != nil || current.Account == nil || current.Account.Profile != company {
		return false
	}
	for _, m := range current.Machines {
		if m.ID == machine && m.User == "" {
			return true
		}
	}
	return false
}
