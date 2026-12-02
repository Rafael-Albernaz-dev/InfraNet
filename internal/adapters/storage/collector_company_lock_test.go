package storage

import (
	"context"
	"slices"
	"testing"
	"time"

	"infradesktop/internal/modules/access"
	"infradesktop/internal/modules/equipment"
)

func TestCollectorCompanyReadWaitIsIndependentOfAnotherCompany(t *testing.T) {
	ctx := t.Context()
	j := newJourneyWithCompany(t)
	q := j.q
	q.Op, q.Name, q.Operation = "company.create", "Other company", companyY
	j.call(q, access.OK)
	j.st.collector = true
	for _, id := range []string{j.q.Profile, companyY} {
		if _, err := j.st.OpenCollectionCompany(ctx, id); err != nil {
			t.Fatal(err)
		}
	}
	waits := make([]time.Duration, 8)
	for index := range waits {
		waits[index] = otherCompanyReadWait(t, j.st, j.q.Profile, companyY)
	}
	slices.Sort(waits)
	p95 := waits[len(waits)-1]
	t.Logf("two scoped clients, eight samples: read p95=%v while another company writes", p95)
	if p95 > 100*time.Millisecond {
		t.Errorf("other-company read took %v, want p95 <= 100ms", p95)
	}
}

func otherCompanyReadWait(t *testing.T, store *Store, a, b string) time.Duration {
	t.Helper()
	held := make(chan struct{})
	done := make(chan equipment.Code, 1)
	go func() {
		done <- store.UpdateEquipment(context.Background(), a, func(*equipment.State) equipment.Code {
			close(held)
			time.Sleep(150 * time.Millisecond)
			return equipment.OK
		})
	}()
	select {
	case <-held:
	case code := <-done:
		t.Fatalf("writer did not enter transaction: %s", code)
	}
	start := time.Now()
	_, read := store.CountTrashedEquipment(t.Context(), b)
	elapsed := time.Since(start)
	if write := <-done; write != equipment.OK || read != equipment.OK {
		t.Fatalf("write=%s read=%s", write, read)
	}
	return elapsed
}
