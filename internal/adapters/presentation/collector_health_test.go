package presentation

import (
	"context"
	"testing"
	"time"

	"infradesktop/internal/adapters/ipc"
	"infradesktop/internal/modules/foundation"
)

type healthTestActions struct{ *ipc.AccountClient }

func (healthTestActions) Call(context.Context, ipc.Request) ipc.Response {
	return ipc.Response{Code: foundation.OK}
}

func TestCollectorStatusDoesNotBlockEquipmentAction(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	defer close(release)
	app := appWithCollectorHealth(t, func(context.Context, ipc.CollectorHealthQuery) ipc.Response {
		close(entered)
		<-release
		return ipc.Response{Code: foundation.Unavailable}
	})
	go app.CollectorStatus()
	<-entered

	action := make(chan EquipmentResult, 1)
	go func() { action <- app.GetTablePreference("company", "activation", "equipment") }()
	select {
	case result := <-action:
		if result.Code != string(foundation.OK) {
			t.Fatal(result.Code)
		}
	case <-time.After(time.Second):
		t.Fatal("equipment action queued behind an unanswered status request")
	}
}

func TestCollectorStatusDiscardsAReplyAfterChangingCompany(t *testing.T) {
	entered := make(chan struct{})
	app := appWithCollectorHealth(t, func(ctx context.Context, _ ipc.CollectorHealthQuery) ipc.Response {
		close(entered)
		<-ctx.Done()
		return ipc.Response{Code: foundation.OK, Data: &ipc.Data{Collector: &ipc.CollectorResult{EquipmentCount: 147}}}
	})
	reply := make(chan CollectorStatusView, 1)
	go func() { reply <- app.CollectorStatus() }()
	<-entered
	app.mu.Lock()
	app.collector.config.SelectedCompany = "other"
	app.collector.closeCollectorHealth()
	app.mu.Unlock()
	select {
	case status := <-reply:
		if status.Code != string(foundation.ProfileChanged) || status.Connected || status.EquipmentCount != 0 {
			t.Fatal(status)
		}
	case <-time.After(time.Second):
		t.Fatal("changing the company did not release the old status request")
	}
}

func appWithCollectorHealth(t *testing.T, read func(context.Context, ipc.CollectorHealthQuery) ipc.Response) *App {
	t.Helper()
	app := newApp(healthTestActions{})
	remote := ipc.NewAccountClient("", "", 0)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	app.collector = &collectorDesktop{remote: remote, config: collectorConfiguration{OnServer: true, SelectedCompany: "company"}}
	app.collector.health = &collectorHealthLane{ctx: ctx, cancel: cancel, remote: remote, read: read}
	return app
}
