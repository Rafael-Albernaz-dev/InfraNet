package storage

import (
	"context"
	"path/filepath"
	"slices"
	"testing"

	"infradesktop/internal/modules/access"
)

func TestCollectorCompanySnapshotContainsOnlySelectedCompany(t *testing.T) {
	ctx := context.Background()
	j := newJourneyWithCompany(t)
	q := j.q
	q.Op, q.Name, q.Operation = "company.create", "Other company", companyY
	j.call(q, access.OK)
	selected := j.q.Profile
	snapshot, err := j.st.CollectorCompanySnapshot(ctx, collectorTestVault(3), selected)
	if err != nil {
		t.Fatal(err)
	}
	defer snapshot.ClearKeys()
	want := []string{collectorCatalog, filepath.Join("companies", selected+".db")}
	if !slices.Equal(snapshot.Files, want) {
		t.Fatalf("unexpected files for a company-scoped export: %v", snapshot.Files)
	}
	copyDB, err := openPrivateDB(filepath.Join(snapshot.Directory, collectorCatalog), false)
	if err != nil {
		t.Fatal(err)
	}
	defer copyDB.Close()
	var companies, grants int
	err = copyDB.QueryRow("SELECT (SELECT count(*) FROM companies), (SELECT count(*) FROM grants)").Scan(&companies, &grants)
	if err != nil || companies != 1 || grants != 0 {
		t.Fatalf("company-scoped export leaked catalog or grants: companies=%d grants=%d err=%v", companies, grants, err)
	}
	state, code := j.st.Read(ctx)
	if code != access.OK || len(state.Companies) != 2 || state.Account.Profile != selected {
		t.Fatal("company export affected the source installation")
	}
}
