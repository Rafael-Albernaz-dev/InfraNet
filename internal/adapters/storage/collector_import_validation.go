package storage

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"

	"infradesktop/internal/modules/access"
)

func validateCollectorCatalog(ctx context.Context, dir string) error {
	db, err := openPrivateDB(filepath.Join(dir, collectorCatalog), false)
	if err != nil {
		return err
	}
	defer db.Close()
	st, err := load(ctx, db)
	if err != nil {
		return err
	}
	var ready, intents int
	err = db.QueryRowContext(ctx, `SELECT
   (SELECT count(*) FROM unit_intents i JOIN companies c ON c.id=i.id AND c.name=i.name WHERE i.ready=1),
   (SELECT count(*) FROM unit_intents)`).Scan(&ready, &intents)
	if err != nil || ready != len(st.Companies) || ready != intents {
		return errors.New("collector catalog and unit intents differ")
	}
	return validateCollectorCompanyFiles(dir, st.Companies)
}

func validateCollectorCompanyFiles(dir string, companies []access.Company) error {
	companyDir := filepath.Join(dir, "companies")
	if err := ownedPrivate(companyDir, true); err != nil {
		return err
	}
	entries, err := os.ReadDir(companyDir)
	if err != nil || len(entries) != len(companies) {
		return errors.New("collector catalog and company files differ")
	}
	for _, company := range companies {
		if !access.ValidCompanyID(company.ID) {
			return errors.New("invalid transferred company ID")
		}
		if err := ownedPrivate(filepath.Join(companyDir, company.ID+".db"), false); err != nil {
			return err
		}
	}
	return nil
}

func verifyMigratedVault(ctx context.Context, db *sql.DB, vault CompanyKeyImporter, installation, company string, wrapped []byte) error {
	if !vault.Ready(installation, company, wrapped) {
		return errors.New("transferred company vault unavailable")
	}
	err := verifyMigratedRecords(ctx, db, "SELECT id,revision,envelope FROM credentials", func(id string, rev uint64, body []byte) bool {
		return vault.VerifyCredential(installation, company, id, rev, body, wrapped)
	})
	if err != nil {
		return err
	}
	return verifyMigratedRecords(ctx, db, "SELECT id,1,body FROM config_versions", func(id string, _ uint64, body []byte) bool {
		return vault.VerifyConfig(installation, company, id, body, wrapped)
	})
}

func verifyMigratedRecords(ctx context.Context, db *sql.DB, query string, verify func(string, uint64, []byte) bool) error {
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var revision uint64
		var body []byte
		if err := rows.Scan(&id, &revision, &body); err != nil {
			return err
		}
		if !verify(id, revision, body) {
			return errors.New("transferred vault record could not be authenticated")
		}
	}
	return rows.Err()
}
