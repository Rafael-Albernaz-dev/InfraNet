package presentation

import "testing"

func TestConcentratorPingMeasurementFollowsConsoleReplies(t *testing.T) {
	measure := &consolePingMeasurement{address: "198.51.100.7"}
	for _, line := range []string{
		"SEQ HOST SIZE TTL TIME STATUS",
		"0 198.51.100.8 64 64 1ms",
		"3 198.51.100.7 64 64 1ms",
	} {
		if _, ok := measure.add(line); ok {
			t.Fatal("published a measurement for an unrelated line")
		}
	}
	sample, ok := measure.add("0 198.51.100.7 timeout")
	if !ok || sample.LossPercent != 100 || sample.AverageNS != nil {
		t.Fatalf("first timeout: %+v", sample)
	}
	sample, ok = measure.add("1 198.51.100.7 64 64 1ms110us")
	if !ok || sample.LossPercent != 50 || sample.AverageNS == nil || *sample.AverageNS != 1110000 {
		t.Fatalf("first reply: %+v", sample)
	}
	sample, ok = measure.add("2 198.51.100.7 64 64 730us")
	if !ok || sample.AverageNS == nil || *sample.AverageNS != 920000 {
		t.Fatalf("second reply: %+v", sample)
	}
}

func TestConcentratorPingPublishesFailureBeforeFirstProbe(t *testing.T) {
	feed := &pingMeasurementFeed{changed: make(chan struct{})}
	measure := &consolePingMeasurement{feed: feed, address: "198.51.100.7"}
	measure.finish("PING_CONTEXT_UNAVAILABLE")
	got, _ := feed.snapshot() // ignored: only the delivered value is relevant.
	if got.Code != "PING_CONTEXT_UNAVAILABLE" || got.AverageNS != nil || got.Version != 1 {
		t.Fatalf("missing failure on the first attempt: %+v", got)
	}
	measure.publish([]byte("0 198.51.100.7 64 64 1ms"))
	got, _ = feed.snapshot() // ignored: only the delivered value is relevant.
	if got.Code != "" || got.AverageNS == nil || *got.AverageNS != 1000000 || got.Version != 2 {
		t.Fatalf("reply did not replace the first failure: %+v", got)
	}
}
