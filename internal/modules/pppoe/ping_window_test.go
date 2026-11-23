package pppoe

import (
	"infradesktop/internal/modules/equipment"
	"testing"
	"time"
)

func TestPingWindowStopsAtFifteenMinutesByDomainClock(t *testing.T) {
	now := time.Date(2026, 11, 14, 12, 0, 0, 0, time.UTC)
	window := PingWindow{Started: now}
	if window.Expired(now.Add(15*time.Minute-time.Nanosecond)) || !window.Expired(now.Add(15*time.Minute)) {
		t.Fatal("15 minute boundary not enforced")
	}
	if PPReadBudget(equipment.PingWindowScope) != 15*time.Minute {
		t.Fatal("worker deadline differs from terminal budget")
	}
}

func TestAPPingShowsNewRepliesAfterReachingTheFirstPageLimit(t *testing.T) {
	rows := make([]PPReadRow, PageSize+2)
	rows[0].Value = "oldest"
	rows[len(rows)-1].Value = "latest"
	job := &RunningJob{
		PPInput: PPInput{Scope: equipment.PingWindowScope, PingAP: "lab-ap"},
		Read:    &PPReadResult{Rows: rows},
	}
	view := &PPView{}
	if code := paginateReadResult(job, preparePingStatusPage(job), view); code != OK {
		t.Fatal(code)
	}
	if view.Total != len(rows) || len(view.Read.Rows) != PageSize ||
		view.Read.Rows[0].Value == "oldest" || view.Read.Rows[PageSize-1].Value != "latest" || view.More {
		t.Fatal("AP ping did not show the latest page")
	}
}
