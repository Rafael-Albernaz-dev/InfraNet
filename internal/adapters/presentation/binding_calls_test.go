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
		if q.Name == "reject" {
			return ipc.Response{Code: foundation.Unavailable}
		}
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

func TestDesktopBindingRecoversAfterFailedCompanyTransition(t *testing.T) {
	client := delayedBindingClient{entered: make(chan struct{})}
	app := newApp(client)
	AttachContext(app, t.Context())
	result := make(chan PPPoEResult, 1)
	go func() { result <- app.GetPPPoECurrent("old", "old-activation", "router") }()
	bindingReply(t, client.entered)
	if r := app.SelectCompany("reject"); r.Code != string(foundation.Unavailable) {
		t.Fatal(r.Code)
	}
	if r := bindingReply(t, result); r.Code != string(foundation.ProfileChanged) {
		t.Fatal(r.Code)
	}
	if r := app.PPPoECollectionStatus("old", "old-activation", "job"); r.Code != "OK" || r.Data == nil {
		t.Fatal(r.Code)
	}
}

func TestDesktopBindingDeadlineCoversLockAdmission(t *testing.T) {
	app := newApp(delayedBindingClient{})
	app.mu.Lock()
	defer app.mu.Unlock()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	reply := make(chan ipcResponse, 1)
	go func() { reply <- app.callBinding(ctx, ipcRequest{Op: "inventory.list"}) }()
	if r := bindingReply(t, reply); r.Code != foundation.Deadline {
		t.Fatal(r.Code)
	}
}

func TestEnlaceBindingDeadlineCoversLockAdmission(t *testing.T) {
	app := newApp(delayedBindingClient{})
	AttachContext(app, t.Context())
	app.mu.Lock()
	defer app.mu.Unlock()
	reply := make(chan RadioResult, 1)
	go func() { reply <- app.GetEnlace("profile", "activation", equipment.RadioInput{}, "") }()
	select {
	case r := <-reply:
		if r.Code != string(foundation.Deadline) {
			t.Fatal(r.Code)
		}
	case <-time.After(ipc.Budget + time.Second):
		t.Fatal("Enlace waited past the IPC deadline for the application lock")
	}
}
