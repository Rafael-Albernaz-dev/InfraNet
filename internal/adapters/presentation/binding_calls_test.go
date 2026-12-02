//go:build !windows

package presentation

import (
	"context"
	"testing"
	"time"

	"infradesktop/internal/adapters/ipc"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/foundation"
)

type delayedBindingClient struct {
	*ipc.AccountClient
	entered chan struct{}
}

func (client delayedBindingClient) Call(ctx context.Context, q ipc.Request) ipc.Response {
	r := ipc.Response{Code: foundation.OK, Data: &ipc.Data{}}
	switch q.Op {
	case "pppoe.current":
		close(client.entered)
		<-ctx.Done()
		// A response that won the network/cancellation race still belongs to
		// the old activation.
		r.Data.PPPoE = &equipment.PPView{}
	case "access.bootstrap":
		r.Data.Profile, r.Data.Activation = "old", "old-activation"
	case "pppoe.collect-status":
		r.Data.PPPoE = &equipment.PPView{}
	case "company.select":
		r.Data.Profile, r.Data.Activation = q.Name, "new-activation"
	}
	return r
}

func TestDesktopStatusAndRateOvertakeOldCompanyRead(t *testing.T) {
	client := delayedBindingClient{entered: make(chan struct{})}
	app := newApp(client)
	AttachContext(app, t.Context())
	result := make(chan PPPoEResult, 1)
	go func() { result <- app.GetPPPoECurrent("old", "old-activation", "router") }()
	select {
	case <-client.entered:
	case <-time.After(time.Second):
		t.Fatal("old-company read did not start")
	}
	status := make(chan Result, 1)
	rate := make(chan PPPoEResult, 1)
	go func() { status <- app.Status() }()
	go func() { rate <- app.PPPoECollectionStatus("old", "old-activation", "job") }()
	if r := bindingReply(t, status); r.Code != "OK" || r.Profile != "old" {
		t.Fatal(r)
	}
	if r := bindingReply(t, rate); r.Code != "OK" || r.Data == nil {
		t.Fatal(r)
	}
	if r := app.SelectCompany("new"); r.Code != "OK" || r.Profile != "new" {
		t.Fatal(r)
	}
	if r := bindingReply(t, result); r.Code != "PROFILE_CHANGED" || r.Data != nil {
		t.Fatalf("old activation reached the binding: %+v", r)
	}
}

func bindingReply[T any](t *testing.T, reply <-chan T) T {
	t.Helper()
	select {
	case r := <-reply:
		return r
	case <-time.After(time.Second):
		t.Fatal("desktop binding did not finish")
		var zero T
		return zero
	}
}
