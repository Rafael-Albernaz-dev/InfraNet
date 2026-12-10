package pulse

import (
	"context"
	"testing"
	"time"

	"infradesktop/internal/modules/equipment"
)

// The AP sheet is waiting when the regular read (once a minute) cancels the sample:
// it must receive the Registration of that regular read, not a false failure.
func TestAPSheetWaiterGetsTheRegularReadThatCancelledItsSample(t *testing.T) {
	c, started, release, _ := registrationDemandFixture(t)
	defer c.Close()
	e := c.entries["ap0"]
	old := &equipment.RadioReading{Family: equipment.RadioRouterOSWirelessV6, Perspective: "AP", Compatible: true,
		At: equipment.PPTime(time.Now().Add(-2100 * time.Millisecond))}
	c.mu.Lock()
	e.registration.reading, e.registration.code = old, equipment.OK
	e.registration.started = time.Now().Add(-2200 * time.Millisecond)
	c.mu.Unlock()
	res := make(chan equipment.Code, 1)
	go func() {
		// ignored: only the code decides what the sheet shows.
		_, code := c.OpenAPRegistration(context.Background(), "company", "ap0")
		res <- code
	}()
	<-started
	c.mu.Lock()
	e.registration.cancel() // same as readSlot
	e.busy = true
	c.mu.Unlock()
	time.Sleep(150 * time.Millisecond)
	fresh := *old
	fresh.At = equipment.PPTime(time.Now())
	c.recordRead(context.Background(), readResult{profile: "company", entry: e, session: e.session, at: time.Now(),
		reading: Reading{APRegistration: &fresh}})
	if code := <-res; code != equipment.OK {
		t.Fatalf("the waiting AP sheet got %s after a good regular read", code)
	}
	close(release)
}
