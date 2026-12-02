package inventory

import (
	"testing"
	"time"
)

func TestQueryStatusWaitsForEndpointRelease(t *testing.T) {
	j := &RunningJob{
		View:     Job{ID: "read", DeviceID: "router", Kind: "device.query-start", State: "SUCCEEDED", Code: OK},
		Finished: time.Now(),
	}
	s := &Service{Jobs: map[string]*RunningJob{"read": j}, Now: time.Now}
	q := Command{Op: "device.query-status", JobID: "read"}
	before, code := s.status(t.Context(), q)
	if code != OK || before == nil || before.State != "RUNNING" {
		t.Fatalf("status while the endpoint is occupied: %v, %s", before, code)
	}
	j.Released = true
	after, code := s.status(t.Context(), q)
	if code != OK || after == nil || after.State != "SUCCEEDED" {
		t.Fatalf("status after endpoint release: %v, %s", after, code)
	}
}
