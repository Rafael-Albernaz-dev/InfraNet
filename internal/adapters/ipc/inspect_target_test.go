package ipc

import (
	"bytes"
	"context"
	"github.com/google/uuid"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/foundation"
	"strings"
	"testing"
)

func TestResolveInspectTargetPrefersActiveAndRefusesAmbiguousWithList(t *testing.T) {
	var out bytes.Buffer
	prev := inspectAmbiguousOut
	inspectAmbiguousOut = &out
	defer func() { inspectAmbiguousOut = prev }()

	inactive := equipment.Device{ID: "id-inactive", Name: "Conc-Antigo", Address: "192.0.2.7", Active: false}
	active := equipment.Device{ID: "id-active", Name: "Conc-Ativo", Address: "192.0.2.7", Active: true}
	otherActive := equipment.Device{ID: "id-active-2", Name: "Conc-Ativo-2", Address: "192.0.2.7", Active: true}

	for _, order := range [][]equipment.Device{{inactive, active}, {active, inactive}} {
		got, _, ok := resolveInspectTargetDevice(order, "192.0.2.7")
		if !ok || got.ID != "id-active" {
			t.Fatalf("expected active device to be preferred, got ok=%v id=%s", ok, got.ID)
		}
	}

	out.Reset()
	if _, _, ok := resolveInspectTargetDevice([]equipment.Device{inactive, active, otherActive}, "192.0.2.7"); ok {
		t.Fatal("expected ambiguous active duplicates to fail")
	}
	msg := out.String()
	if !strings.Contains(msg, "id-active") || !strings.Contains(msg, "Conc-Ativo") ||
		!strings.Contains(msg, "id-active-2") || !strings.Contains(msg, "Conc-Ativo-2") ||
		strings.Contains(msg, "id-inactive") {
		t.Fatalf("unexpected ambiguous active list: %q", msg)
	}

	out.Reset()
	inactive2 := equipment.Device{ID: "id-inactive-2", Name: "Conc-Antigo-2", Address: "192.0.2.7", Active: false}
	if _, _, ok := resolveInspectTargetDevice([]equipment.Device{inactive, inactive2}, "192.0.2.7"); ok {
		t.Fatal("expected multiple inactive duplicates to fail")
	}
	if !strings.Contains(out.String(), "id-inactive") || !strings.Contains(out.String(), "id-inactive-2") {
		t.Fatalf("expected inactive duplicates list, got %q", out.String())
	}

	got, _, ok := resolveInspectTargetDevice([]equipment.Device{active, otherActive}, "id-active-2")
	if !ok || got.ID != "id-active-2" {
		t.Fatalf("expected explicit ID to resolve unambiguously, got ok=%v id=%s", ok, got.ID)
	}
}

func TestInspectorReadPrefersActiveAndRefusesDuplicateActiveWithInvalidRequest(t *testing.T) {
	fx := newInspectFixture(t)
	ctx := context.Background()
	if code := fx.inspector.Login(ctx, "isolated-inspect-password"); code != foundation.OK {
		t.Fatal(code)
	}

	var out bytes.Buffer
	prev := inspectAmbiguousOut
	inspectAmbiguousOut = &out
	defer func() { inspectAmbiguousOut = prev }()

	dupID := fx.enrollAndPinDevice(t, "Concentrador-Duplicado", "127.0.0.1", equipment.RoleConcentrator)
	if _, code := fx.inspector.Read(ctx, "127.0.0.1", "sessions", false); code != foundation.Invalid {
		t.Fatalf("expected INVALID_REQUEST for two active devices on same IP, got %s", code)
	}
	if !strings.Contains(out.String(), fx.concID) || !strings.Contains(out.String(), "Concentrador-Teste") ||
		!strings.Contains(out.String(), dupID) || !strings.Contains(out.String(), "Concentrador-Duplicado") {
		t.Fatalf("missing device id/name list in %q", out.String())
	}

	gotDev := fx.uiClient.Call(ctx, Request{
		Op: "inventory.get", ExpectedProfile: fx.uiClient.profile, ExpectedActivation: fx.uiClient.activation,
		Equipment: &EquipmentInput{ID: dupID},
	})
	if gotDev.Code != foundation.OK || gotDev.Data == nil || gotDev.Data.Equipment == nil || gotDev.Data.Equipment.Device == nil {
		t.Fatalf("inventory.get failed: %s", gotDev.Code)
	}
	if r := fx.uiClient.Call(ctx, Request{
		Op: "inventory.set-active", ExpectedProfile: fx.uiClient.profile, ExpectedActivation: fx.uiClient.activation,
		Equipment: &EquipmentInput{
			ID: dupID, Revision: gotDev.Data.Equipment.Device.Revision,
			Operation: uuid.NewString(), Active: false,
		},
	}); r.Code != foundation.OK {
		t.Fatalf("deactivate failed: %s", r.Code)
	}
	report, code := fx.inspector.Read(ctx, "127.0.0.1", "sessions", false)
	if code != foundation.OK || report == nil || report.DeviceID != fx.concID {
		t.Fatalf("expected active concentrator %s, got code=%s report=%+v", fx.concID, code, report)
	}
}
