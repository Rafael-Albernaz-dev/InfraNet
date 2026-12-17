package storage

import (
	"context"
	"strings"
	"testing"

	"infradesktop/internal/modules/equipment"
)

func TestEnlaceRoundTransfersReassignedAddressOnce(t *testing.T) {
	t.Parallel()
	f := newEnlaceFixture(t, 2)
	a, b := f.observation.Rows[0], f.observation.Rows[1]
	if code := aceiteBindRow(t, f, a, nil); code != equipment.OK {
		t.Fatal(code)
	}
	cpe := aceiteCPEAt(t, f, a.Address)
	b.Address = a.Address
	f.publish(t, []equipment.PPRow{a, b})
	f.round()
	if aceiteLinkedCPE(t, f, a.Login) != cpe.ID || aceiteLinkedCPE(t, f, b.Login) != "" {
		t.Fatal("shared online address transferred")
	}
	f.publish(t, []equipment.PPRow{b})
	f.round()
	f.round()
	if aceiteLinkedCPE(t, f, a.Login) != "" || aceiteLinkedCPE(t, f, b.Login) != cpe.ID {
		t.Fatal("automatic transfer failed")
	}
	events, total, code := f.j.st.ListEvents(context.Background(), companyX,
		equipment.EventQuery{DeviceID: cpe.ID, Kind: equipment.EventCPETransferred})
	if code != equipment.OK || total != 1 || events[0].Severity != equipment.EventLow ||
		events[0].Before != a.Login || events[0].After != b.Login {
		t.Fatal(code, events)
	}
}

func TestTransferAlsoReplacesDestinationsOldAntenna(t *testing.T) {
	t.Parallel()
	f := newEnlaceFixture(t, 2)
	a, b := f.observation.Rows[0], f.observation.Rows[1]
	for _, row := range []equipment.PPRow{a, b} {
		if code := aceiteBindRow(t, f, row, nil); code != equipment.OK {
			t.Fatal(code)
		}
	}
	previous := aceiteCPEAt(t, f, b.Address)
	cpe := aceiteCPEAt(t, f, a.Address)
	b.Address, b.Caller = a.Address, "02:00:00:00:0a:01"
	f.publish(t, []equipment.PPRow{b})
	if code := aceiteBindRow(t, f, b, &cpe); code != equipment.OK {
		t.Fatal(code)
	}
	if aceiteLinkedCPE(t, f, a.Login) != "" || aceiteLinkedCPE(t, f, b.Login) != cpe.ID ||
		aceiteCPEAt(t, f, previous.Address).CPELogin != nil {
		t.Fatal("obsolete associations remain")
	}
	events, total, code := f.j.st.ListEvents(context.Background(), companyX,
		equipment.EventQuery{DeviceID: cpe.ID, Kind: equipment.EventCPETransferred})
	if code != equipment.OK || total != 1 || events[0].Before != a.Login || events[0].After != b.Login ||
		!strings.Contains(events[0].Subject, b.Address) || !strings.Contains(events[0].Subject, "WLAN") {
		t.Fatal(code, events)
	}
}
