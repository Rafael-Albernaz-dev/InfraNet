package storage

import (
	"context"
	"database/sql"
	"os"
	"testing"
)

func TestCompanyIntegrityCheckedOnceAcrossCollectorHandles(t *testing.T) {
	j := newJourneyWithCompany(t)
	dir, id := j.st.dir, j.st.unitID
	if id == "" {
		t.Fatal("fixture has no active company")
	}
	if err := j.st.Close(); err != nil {
		t.Fatal(err)
	}
	checks := 0
	store, err := openStoreMode(dir, func(point string) {
		if point == "company-quick-check" {
			checks++
		}
	}, true)
	if err != nil {
		t.Fatal(err)
	}
	j.st = store
	worker, err := store.OpenCollectionCompany(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if checks != 1 || store.unit == worker.unit {
		t.Fatalf("integrity checks=%d, shared connection=%t", checks, store.unit == worker.unit)
	}
}

func TestCompanyIntegrityRejectsCorruptReplacement(t *testing.T) {
	j := newJourneyWithCompany(t)
	store, id := j.st, j.st.unitID
	path, err := store.unitPath(id)
	if err != nil {
		t.Fatal(err)
	}
	stage := path + ".replacement"
	if _, err = store.unit.Exec("VACUUM INTO ?", stage); err != nil {
		t.Fatal(err)
	}
	if err = os.Chmod(stage, 0600); err != nil {
		t.Fatal(err)
	}
	corruptCompanyConstraint(t, stage)
	if err = store.unit.Close(); err != nil {
		t.Fatal(err)
	}
	store.unit = nil
	if err = os.Rename(stage, path); err != nil {
		t.Fatal(err)
	}
	if db, err := store.openUnit(id); err == nil {
		db.Close()
		t.Fatal("corrupt replacement passed validation in the same process")
	}
	if err = store.Close(); err != nil {
		t.Fatal(err)
	}
	if store, err := Open(store.dir); err == nil {
		store.Close()
		t.Fatal("corrupt file passed startup validation")
	}
}

func corruptCompanyConstraint(t *testing.T, path string) {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err = db.Exec(`CREATE TABLE fixture_check (value INTEGER CHECK (value > 0));
		PRAGMA ignore_check_constraints=ON; INSERT INTO fixture_check VALUES (-1);`); err != nil {
		t.Fatal(err)
	}
}
