package storage

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"testing"

	"infradesktop/internal/modules/access"
)

func TestCollectorCompanySnapshotContainsOnlySelectedCompany(t *testing.T) {
	for _, count := range []int{2, 3} {
		t.Run(fmt.Sprint(count), func(t *testing.T) {
			verifyCompanyScopedSnapshot(t, count)
		})
	}
}

func verifyCompanyScopedSnapshot(t *testing.T, count int) {
	t.Helper()
	ctx := context.Background()
	j := newJourneyWithCompany(t)
	for i, id := range []string{companyY, "00000000-0000-4000-8000-000000000003"}[:count-1] {
		q := j.q
		q.Op, q.Name, q.Operation = "company.create", fmt.Sprintf("Other company %d", i), id
		j.call(q, access.OK)
	}
	if _, err := j.st.db.Exec("INSERT INTO unit_intents(id,name,ready) VALUES(?,?,0)",
		"00000000-0000-4000-8000-000000000004", "Pending company"); err != nil {
		t.Fatal(err)
	}
	selected := j.q.Profile
	snapshot, err := j.st.CollectorCompanySnapshot(ctx, collectorTestVault(3), selected)
	if err != nil {
		t.Fatal(err)
	}
	defer snapshot.Close()
	want := []string{collectorCatalog, filepath.Join("companies", selected+".db")}
	if !slices.Equal(snapshot.Files, want) {
		t.Fatalf("unexpected files for a company-scoped export: %v", snapshot.Files)
	}
	copyDB, err := openPrivateDB(filepath.Join(snapshot.Directory, collectorCatalog), false)
	if err != nil {
		t.Fatal(err)
	}
	defer copyDB.Close()
	var companies, intents, grants int
	err = copyDB.QueryRow(`SELECT (SELECT count(*) FROM companies WHERE id=?),
   (SELECT count(*) FROM unit_intents), (SELECT count(*) FROM grants)`, selected).Scan(&companies, &intents, &grants)
	if err != nil || companies != 1 || intents != 1 || grants != 0 {
		t.Fatalf("company-scoped export leaked catalog or grants: companies=%d intents=%d grants=%d err=%v",
			companies, intents, grants, err)
	}
	state, code := j.st.Read(ctx)
	if code != access.OK || len(state.Companies) != count || state.Account.Profile != selected {
		t.Fatal("company export affected the source installation")
	}
}
