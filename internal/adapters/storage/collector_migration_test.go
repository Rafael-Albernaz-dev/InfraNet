package storage

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"infradesktop/internal/adapters/vault"
	"infradesktop/internal/modules/access"
	"infradesktop/internal/modules/equipment"
)

func TestCollectorMigrationRequiresKeysAndKeepsSourceReadable(t *testing.T) {
	ctx := context.Background()
	source := newJourneyWithCompany(t)
	oldVault, newVault := collectorTestVault(0x12), collectorTestVault(0x78)
	installation, company := source.st.installation, source.q.Profile
	const credential = "fixture-credential"
	const value = "synthetic collector migration secret"
	body, wrapped, code := oldVault.Seal(installation, company, credential, 1, value, nil)
	if code != equipment.OK {
		t.Fatal(code)
	}
	if _, err := source.st.unit.Exec("INSERT INTO vault_key(singleton,envelope) VALUES(1,?)", wrapped); err != nil {
		t.Fatal(err)
	}
	if _, err := source.st.unit.Exec("INSERT INTO credentials(id,alias,username,revision,envelope) VALUES(?,?,?,?,?)",
		credential, "Fixture", "fixture", 1, body); err != nil {
		t.Fatal(err)
	}
	snapshot, err := source.st.CollectorSnapshot(ctx, oldVault)
	if err != nil {
		t.Fatal(err)
	}
	defer snapshot.Close()
	root := privateDir(t)
	target, err := OpenCollector(root)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { target.Close() }()
	machine := access.Machine{ID: "fixture", Name: "fixture"}
	if err := target.PromoteCollector(ctx, stageCollectorTest(t, root, snapshot), newVault, nil, machine, nil); err == nil {
		t.Fatal("committed migrations with a missing key")
	}
	if !target.CollectorEmpty(ctx) {
		t.Fatal("failed migration published state")
	}
	rejectInvalidCollectorVault(t, root, snapshot, target, machine, newVault)
	verifyCollectorMigration(t, root, snapshot, target, machine, newVault)
	if got, c := oldVault.Open(installation, company, credential, 1, body, wrapped); c != equipment.OK || got != value {
		t.Fatal("migration changed the original credential")
	}
	if got, c := newVault.Open(installation, company, credential, 1, body, collectorWrapped(t, target)); c != equipment.OK || got != value {
		t.Fatal("promoted credential failed to open with the destination key")
	}
	if err = target.Close(); err != nil {
		t.Fatal(err)
	}
	target, err = OpenCollector(root)
	if err != nil || target.CollectorEmpty(ctx) {
		t.Fatal("collector did not reopen with the published state", err)
	}
}

func rejectInvalidCollectorVault(t *testing.T, root string, snapshot *CollectorSnapshot,
	target *Store, machine access.Machine, newVault *vault.Vault,
) {
	t.Helper()
	ctx := context.Background()
	wrong := []CollectorCompanyKey{{Company: snapshot.Keys[0].Company, KeyID: snapshot.Keys[0].KeyID, Key: bytes.Repeat([]byte{0xee}, 32)}}
	if err := target.PromoteCollector(ctx, stageCollectorTest(t, root, snapshot), newVault, wrong, machine, nil); err == nil {
		t.Fatal("published a database whose credentials could not be authenticated")
	}
	if !target.CollectorEmpty(ctx) {
		t.Fatal("failed credential validation published state")
	}
}

func verifyCollectorMigration(t *testing.T, root string, snapshot *CollectorSnapshot,
	target *Store, machine access.Machine, newVault *vault.Vault,
) {
	t.Helper()
	ctx := context.Background()
	dir := stageCollectorTest(t, root, snapshot)
	if err := target.PromoteCollector(ctx, dir, newVault, snapshot.Keys, machine, nil); err != nil {
		t.Fatal(err)
	}
	st, c := target.Read(ctx)
	if c != access.OK || st.Account == nil || len(st.Machines) != 1 || len(st.Grants) != 0 {
		t.Fatal("migrated administrator or machine missing")
	}
	if len(st.Companies) == 0 {
		t.Fatal("no companies migrated")
	}
}

func collectorTestVault(fill byte) *vault.Vault {
	return vault.New(func() ([]byte, error) { return bytes.Repeat([]byte{fill}, 32), nil })
}

func collectorWrapped(t *testing.T, s *Store) []byte {
	t.Helper()
	var value []byte
	if err := s.unit.QueryRow("SELECT envelope FROM vault_key WHERE singleton=1").Scan(&value); err != nil {
		t.Fatal(err)
	}
	return value
}

func stageCollectorTest(t *testing.T, root string, snapshot *CollectorSnapshot) string {
	t.Helper()
	dir, err := os.MkdirTemp(root, "collector-import-")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "companies"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, file := range snapshot.Files {
		from, err := os.Open(filepath.Join(snapshot.Directory, file))
		if err != nil {
			t.Fatal(err)
		}
		out, err := os.OpenFile(filepath.Join(dir, file), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			from.Close()
			t.Fatal(err)
		}
		if _, err = io.Copy(out, from); err != nil {
			t.Fatal(err)
		}
		out.Close()
		from.Close()
	}
	return dir
}

func TestCollectorInvitePersistsAcrossStoreReopen(t *testing.T) {
	ctx := context.Background()
	j := newJourneyWithCompany(t)
	q := j.q
	q.Op, q.Name, q.Role = "access.user-invite", "fixture-tech", access.RoleTechnician
	invite := j.call(q, access.OK)
	if err := j.st.Close(); err != nil {
		t.Fatal(err)
	}
	var err error
	j.st, err = Open(j.st.dir)
	if err != nil {
		t.Fatal(err)
	}
	st, code := j.st.Read(ctx)
	if code != access.OK || len(st.Users) != 1 || st.Users[0].InviteUntil.Sub(j.now) != 24*time.Hour {
		t.Fatal("invitation expiration not persisted")
	}
	if bytes.Contains(st.Users[0].InviteDigest, []byte(invite.Invite)) {
		t.Fatal("clear invitation stored")
	}
}
