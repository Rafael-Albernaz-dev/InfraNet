//go:build !windows

package presentation

import (
	"context"
	"sync"
	"testing"
	"time"

	"infradesktop/internal/adapters/ipc"
)

func TestSelectCompanyWhileEightInventoryReadersPoll(t *testing.T) {
	app := newOperationalRig(t).app
	const password = "isolated company polling password"
	if app.Register("technical", password).Code != "OK" || app.AckRecovery().Code != "OK" ||
		app.Login("technical", password, false).Code != "OK" {
		t.Fatal("account setup")
	}
	old := createPollingCompany(t, app, "Old")
	next := createPollingCompany(t, app, "Next")
	active := app.SelectCompany(old)
	if active.Code != "OK" {
		t.Fatal(active.Code)
	}

	ctx, cancel := context.WithCancel(t.Context())
	var workers sync.WaitGroup
	firstRead := make(chan struct{}, 8)
	defer func() {
		cancel()
		workers.Wait()
	}()
	for range cap(firstRead) {
		workers.Go(func() {
			pollInventory(ctx, app, active, firstRead)
		})
	}
	for range cap(firstRead) {
		<-firstRead
	}

	switched := app.SelectCompany(next)
	if switched.Code != "OK" || switched.Profile != next || switched.Activation == active.Activation {
		t.Fatalf("company switch while polling: code=%s profile changed=%t", switched.Code, switched.Profile == next)
	}
	got := app.ListEquipment(next, switched.Activation, "", 0, false)
	if got.Code != "OK" || got.Data == nil {
		t.Fatalf("inventory after switch: %s", got.Code)
	}
}

func createPollingCompany(t *testing.T, app *App, name string) string {
	t.Helper()
	created := app.CreateCompany(name)
	for _, company := range created.Companies {
		if created.Code == "OK" && company.Name == name {
			return company.ID
		}
	}
	t.Fatalf("create company: %s", created.Code)
	return ""
}

func pollInventory(ctx context.Context, app *App, active Result, firstRead chan<- struct{}) {
	app.ListEquipment(active.Profile, active.Activation, "", 0, false)
	firstRead <- struct{}{}
	tick := time.NewTicker(ipc.Budget / 100)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			app.ListEquipment(active.Profile, active.Activation, "", 0, false)
		}
	}
}
