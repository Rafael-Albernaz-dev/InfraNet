package pulse

import (
	"context"
	"fmt"
	"testing"
	"time"

	"infradesktop/internal/modules/equipment"
)

type registrationProbe struct {
	id      string
	started chan string
	release chan struct{}
}

func (*registrationProbe) Read(context.Context, ReadTarget) (Reading, ReadFault) {
	return Reading{}, ReadOK
}

func (*registrationProbe) Close() {}

func (p *registrationProbe) ReadAPRegistration(ctx context.Context) (*equipment.RadioReading, equipment.Code) {
	p.started <- p.id
	select {
	case <-p.release:
		return &equipment.RadioReading{
			Family: equipment.RadioRouterOSWirelessV6, Perspective: "AP", Compatible: true,
			At: equipment.PPTime(time.Now()),
			Clients: []equipment.RadioClient{{MAC: "02:00:5E:00:00:01", BSSID: "02:00:5E:00:00:02", Interface: "wlan1",
				Metrics: []equipment.RadioMetric{{Name: "signal", Value: -65, Unit: "dBm", Quality: "observed"}}}},
		}, equipment.OK
	case <-ctx.Done():
		return nil, equipment.APRegistrationTimeout
	}
}

func TestVisibleStationDemandSharesAReadAcrossWindowsAndBoundsAPConcurrency(t *testing.T) {
	t.Parallel()
	c, started, release, stations := registrationDemandFixture(t)
	defer c.Close()
	now := time.Now()
	c.APStationSignals("company", append([]equipment.APStation{stations[0]}, stations...), now)
	c.APStationSignals("company", stations, now)
	for _, id := range []string{"ap0", "ap1", "ap2", "ap3"} {
		select {
		case <-time.After(time.Second):
			t.Fatalf("missing active registration for %s", id)
		case <-started:
		}
	}
	c.mu.Lock()
	active := len(c.registrationSlots)
	waiting := c.entries["ap4"].registration.running
	done := c.entries["ap0"].registrationChanged()
	c.mu.Unlock()
	if active != 4 || waiting {
		t.Fatalf("unexpected admission: %d active, fifth running %v", active, waiting)
	}
	close(release)
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("shared registration never finished")
	}
	a := c.APStationSignals("company", stations[:1], now)
	b := c.APStationSignals("company", stations[:1], now)
	if a[0].RX == nil || b[0].RX == nil || *a[0].RX != -65 || *b[0].RX != -65 {
		t.Fatal("the same AP reading did not reach both windows")
	}
	select {
	case id := <-started:
		t.Fatalf("started a duplicate registration on %s", id)
	default:
	}
}

func registrationDemandFixture(t *testing.T) (*ReadCollector, chan string, chan struct{}, []equipment.APStation) {
	t.Helper()
	c := NewReadCollector(nil, nil, nil, 4)
	c.profile = "company"
	started, release := make(chan string, 5), make(chan struct{})
	var stations []equipment.APStation
	for i := range 5 {
		id := fmt.Sprintf("ap%d", i)
		ctx, cancel := context.WithCancel(context.Background())
		c.entries[id] = &readEntry{ctx: ctx, cancel: cancel, target: ReadTarget{ID: id, Role: equipment.RoleAP},
			session: &registrationProbe{id: id, started: started, release: release}}
		stations = append(stations, equipment.APStation{
			AP: id, MAC: "02:00:5E:00:00:01", BSSID: "02:00:5E:00:00:02", Interface: "wlan1"})
	}
	return c, started, release, stations
}

func TestAPWaiterReturnsUnreachableOnConnectionLossAndRecoversOnNextRead(t *testing.T) {
	c, started, release, _ := registrationDemandFixture(t)
	defer c.Close()
	defer close(release)
	e := c.entries["ap0"]
	session := e.session
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	result := make(chan equipment.Code, 1)
	go func() {
		// ignored: connection loss must return a diagnostic without a reading.
		_, code := c.OpenAPRegistration(ctx, "company", "ap0")
		result <- code
	}()
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal("the fixture did not start the requested Registration")
	}
	c.mu.Lock()
	e.registration.cancel()
	e.busy = true
	c.mu.Unlock()
	c.recordRead(ctx, readResult{profile: "company", at: time.Now(), entry: e, session: session, fault: ReadLost})
	if code := <-result; code != equipment.APRegistrationUnreachable {
		t.Fatalf("connection loss must show unavailable without waiting indefinitely: %s", code)
	}

	recovered := &equipment.RadioReading{At: equipment.PPTime(time.Now()), Compatible: true,
		Family: equipment.RadioRouterOSWirelessV6, Perspective: "AP"}
	c.mu.Lock()
	e.session = session
	c.mu.Unlock()
	c.recordRead(ctx, readResult{profile: "company", at: time.Now(), entry: e, session: session,
		reading: Reading{APRegistration: recovered}})
	got, code := c.OpenAPRegistration(ctx, "company", "ap0")
	if code != equipment.OK || got != recovered {
		t.Fatalf("the next regular read must restore the sheet: %s", code)
	}
}
