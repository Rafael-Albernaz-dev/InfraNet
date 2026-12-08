package atlasclient

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"infradesktop/internal/modules/atlassync"
	"infradesktop/internal/modules/equipment"
)

func TestEnrollDistinguishesRejectionAndNoResponseWithoutRetry(t *testing.T) {
	env := newTestEnv(t, time.Now)
	for _, tc := range []struct {
		name   string
		status int
		body   string
		err    error
		want   equipment.Code
	}{
		{name: "collector active", status: 409, body: "COLLECTOR_ACTIVE", want: atlassync.EnrollCollectorActive},
		{name: "rate limit", status: 429, want: atlassync.EnrollRateLimited},
		{name: "deadline", err: context.DeadlineExceeded, want: atlassync.EnrollUnreachable},
		{name: "refused", err: &net.OpError{Op: "dial", Net: "tcp", Err: syscall.ECONNREFUSED}, want: atlassync.EnrollUnreachable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var requests atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost || r.URL.Path != "/v1/enroll" {
					t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
				}
				w.WriteHeader(tc.status)
				fmt.Fprintf(w, `{"error":%q}`, tc.body)
			}))
			defer server.Close()
			env.svc.Client = &Client{HTTP: &http.Client{Transport: enrollTestTransport(func(r *http.Request) (*http.Response, error) {
				requests.Add(1)
				if tc.err != nil {
					return nil, tc.err
				}
				return server.Client().Transport.RoundTrip(r)
			})}}
			_, code := env.svc.Link(t.Context(), env.compA, server.URL, "fixture-invite")
			if code != tc.want || requests.Load() != 1 {
				t.Fatalf("code=%s, requests=%d; want %s and one request", code, requests.Load(), tc.want)
			}
		})
	}
}

type enrollTestTransport func(*http.Request) (*http.Response, error)

func (f enrollTestTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}
