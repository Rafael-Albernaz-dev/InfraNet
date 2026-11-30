package presentation

import (
	"context"
	"slices"
	"testing"
	"time"

	"infradesktop/internal/adapters/ipc"
	"infradesktop/internal/modules/foundation"
)

func TestCollectorLoginReportsIndependentResultsForRegisteredUser(t *testing.T) {
	sites := map[string]ipc.DesktopCollector{
		"correct": {User: "admin"}, "incorrect": {User: "ADMIN"}, "unreachable": {User: "admin"},
		"other": {User: "other"},
	}
	ids := matchingCollectorSites(sites, "Admin")
	if !slices.Equal(ids, []string{"correct", "incorrect", "unreachable"}) {
		t.Fatalf("login contacted a site without the requested user: %v", ids)
	}
	started := make(chan string, len(ids))
	release := make(chan struct{})
	done := make(chan map[string]collectorLoginResult, 1)
	go func() {
		done <- authenticateCollectorSites(context.Background(), ids, func(ctx context.Context, id string) collectorLoginResult {
			if deadline, ok := ctx.Deadline(); !ok || time.Until(deadline) > collectorLoginTimeout {
				t.Error("attempt has no per-collector deadline")
			}
			started <- id
			<-release
			return collectorLoginResult{view: collectorLoginFixture(id)}
		})
	}()
	timer := time.NewTimer(time.Second)
	defer timer.Stop()
	for range ids {
		select {
		case <-started:
		case <-timer.C:
			close(release)
			t.Fatal("attempts were not started concurrently")
		}
	}
	close(release)
	results := <-done
	if !results["correct"].view.Authenticated ||
		results["incorrect"].view.Code != string(foundation.Unauthenticated) ||
		results["unreachable"].view.Code != string(foundation.Unavailable) {
		t.Fatalf("login outcomes were conflated: %v", results)
	}
}

func collectorLoginFixture(id string) Result {
	switch id {
	case "correct":
		return Result{Code: "OK", Authenticated: true}
	case "incorrect":
		return Result{Code: string(foundation.Unauthenticated)}
	default:
		return Result{Code: string(foundation.Unavailable)}
	}
}
