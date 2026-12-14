package ipc

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/uuid"

	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/foundation"
)

func pulsePolicyFixtureCall(t *testing.T, fx *inspectFixture, op string, input *EquipmentInput, want foundation.Code) *equipment.View {
	t.Helper()
	r := fx.uiClient.Call(context.Background(), Request{Op: op, Equipment: input, ExpectedProfile: fx.uiClient.profile,
		ExpectedActivation: fx.uiClient.activation})
	if r.Code != want {
		t.Fatalf("%s code=%s want %s", op, r.Code, want)
	}
	if r.Data == nil {
		return nil
	}
	return r.Data.Equipment
}

func TestPulsePolicyIPCAndInspector(t *testing.T) {
	fx := newInspectFixture(t)
	initial := pulsePolicyFixtureCall(t, fx, "inventory.get", &EquipmentInput{ID: fx.concID}, foundation.OK).PulsePolicy
	if initial == nil || initial.Own.Revision != 0 || initial.Sources.PingSeconds.Kind != "default" {
		t.Fatalf("initial policy = %+v", initial)
	}
	invalid := Request{Op: equipment.SetPulsePolicyOp, ExpectedProfile: fx.uiClient.profile, ExpectedActivation: fx.uiClient.activation,
		Equipment: &EquipmentInput{ID: fx.concID, Operation: uuid.NewString(), PingSeconds: 5}}
	if result := fx.uiClient.Call(context.Background(), invalid); result.Code != foundation.Invalid || result.ErrorDetail == nil ||
		!strings.Contains(result.ErrorDetail.Reason, "mínimo 10 s") {
		t.Fatalf("range error did not cross IPC: %s %+v", result.Code, result.ErrorDetail)
	}
	set := &EquipmentInput{ID: fx.concID, Operation: uuid.NewString(), PingSeconds: 60, LossesToOffline: 5}
	want := equipment.PulsePolicy{PingSeconds: 60, LossesToOffline: 5, ReadSeconds: 60}
	for range 2 {
		got := pulsePolicyFixtureCall(t, fx, equipment.SetPulsePolicyOp, set, foundation.OK).PulsePolicy
		if got == nil || got.Effective != want || got.Own.Revision != 1 || got.Sources.PingSeconds.ID != fx.concID ||
			got.Sources.ReadSeconds.Kind != "default" {
			t.Fatalf("stored policy = %+v", got)
		}
	}
	stale := *set
	stale.Operation, stale.PingSeconds = uuid.NewString(), 120
	pulsePolicyFixtureCall(t, fx, equipment.SetPulsePolicyOp, &stale, foundation.Code(equipment.Revision))
	assertInspectorPulsePolicy(t, fx, stale, want)
}

func assertInspectorPulsePolicy(t *testing.T, fx *inspectFixture, stale EquipmentInput, want equipment.PulsePolicy) {
	t.Helper()
	ctx := context.Background()
	if code := fx.inspector.Login(ctx, "isolated-inspect-password"); code != foundation.OK {
		t.Fatal(code)
	}
	stale.Revision = 1
	if got := fx.inspector.authCall(ctx, Request{Op: equipment.SetPulsePolicyOp, Equipment: &stale}); got.Code != foundation.Denied {
		t.Fatalf("inspector write: %s", got.Code)
	}
	detail, code := fx.inspector.Device(ctx, fx.concID, false)
	if code != foundation.OK || detail == nil || detail.PulsePolicy == nil || *detail.PulsePolicy != want {
		t.Fatalf("inspector effective policy: detail=%+v code=%s", detail, code)
	}
	if collectorParallelRead(equipment.SetPulsePolicyOp) || relayInspectorRead(Request{Op: equipment.SetPulsePolicyOp}) ||
		!relayOperationAllowed(relayHello{}, equipment.SetPulsePolicyOp) {
		t.Fatal("wrong collector relay admission")
	}
}

func TestCompanyPulsePolicyIsVisibleToTechnicianAndOnlyAdminCanChangeIt(t *testing.T) {
	ctx := context.Background()
	fx := newInspectFixture(t)
	if err := fx.server.EnableCollectorRelay(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	set := &EquipmentInput{Operation: uuid.NewString(), PingSeconds: 30, LossesToOffline: 5, ReadSeconds: 90}
	pulsePolicyFixtureCall(t, fx, equipment.SetPulsePolicyOp, set, foundation.OK)
	groupID := uuid.NewString()
	group := &EquipmentInput{ID: groupID, Operation: uuid.NewString(), Name: "Torre"}
	pulsePolicyFixtureCall(t, fx, "inventory.group-create", group, foundation.OK)
	rule := &EquipmentInput{ID: fx.concID, Operation: uuid.NewString(), PingSeconds: 60}
	pulsePolicyFixtureCall(t, fx, equipment.SetPulsePolicyOp, rule, foundation.OK)
	list := pulsePolicyFixtureCall(t, fx, equipment.ListPulsePoliciesOp, &EquipmentInput{}, foundation.OK).PulsePolicies
	if list == nil || list.Default.Effective.PingSeconds != 30 || list.Default.Own.AlteredBy == "" || list.Default.Own.AlteredAt == "" ||
		len(list.Rules) != 1 || list.Rules[0].InUse != 1 || list.Rules[0].Effective.ReadSeconds != 90 {
		t.Fatalf("catalog = %+v", list)
	}
	remove := &EquipmentInput{ID: fx.concID, Operation: uuid.NewString(), Revision: 1}
	pulsePolicyFixtureCall(t, fx, equipment.RemovePulsePolicyOp, remove, foundation.OK)
	view := pulsePolicyFixtureCall(t, fx, "inventory.get", &EquipmentInput{ID: fx.concID}, foundation.OK).PulsePolicy
	if view.Effective != list.Default.Effective || view.Sources.PingSeconds.Kind != "company" || view.Own.Revision != 2 {
		t.Fatalf("expected company policy after remove: %+v", view)
	}
	assertTechPulsePolicyPermissions(t, ctx, fx, set, rule)
}

func assertTechPulsePolicyPermissions(t *testing.T, ctx context.Context, fx *inspectFixture, set, rule *EquipmentInput) {
	t.Helper()
	session, activation, owner := provisionTechAtlasSession(t, ctx, fx)
	req := Request{Capability: fx.server.capability, Session: session, Profile: fx.companyID, Activation: activation,
		ExpectedProfile: fx.companyID, ExpectedActivation: activation, Op: equipment.ListPulsePoliciesOp, Equipment: &EquipmentInput{}}
	result := fx.server.dispatchEquipment(ctx, fx.server.uid, req, owner)
	if result.Code != foundation.OK || result.Data == nil || result.Data.Equipment.PulsePolicies == nil {
		t.Fatalf("technical account cannot read: %s", result.Code)
	}
	req.Op, req.Equipment = equipment.SetPulsePolicyOp, set
	if result := fx.server.dispatchEquipment(ctx, fx.server.uid, req, owner); result.Code != foundation.Denied {
		t.Fatalf("technician set: %s", result.Code)
	}
	req.Op, req.Equipment = equipment.RemovePulsePolicyOp, &EquipmentInput{ID: rule.ID, Revision: 1, Operation: uuid.NewString()}
	if result := fx.server.dispatchEquipment(ctx, fx.server.uid, req, owner); result.Code != foundation.Denied {
		t.Fatalf("technician remove: %s", result.Code)
	}
}

func TestPulsePolicyCatalogFrameCarriesLargeInventories(t *testing.T) {
	r := equipment.PulsePolicyDevice{
		ID: "aaaaaaaa-aaaa-4aaa-aaaa-aaaaaaaaaaaa", Name: strings.Repeat("<", 80), Group: strings.Repeat("<", 320),
		Role: equipment.RoleConcentrator, Policy: equipment.PulsePolicy{PingSeconds: 10, LossesToOffline: 3, ReadSeconds: 60},
	}
	devices := make([]equipment.PulsePolicyDevice, equipment.MaxDevices)
	for i := range devices {
		devices[i] = r
	}
	view := equipment.View{PulsePolicies: &equipment.PulsePolicyCatalog{Devices: devices}}
	body, err := json.Marshal(view)
	if err != nil || len(body) <= MaxConfigFrame || len(body) > equipmentResponseLimit(equipment.ListPulsePoliciesOp) {
		t.Fatalf("catalog size=%d err=%v", len(body), err)
	}
	if clientFrameLimit(equipment.ListPulsePoliciesOp, true) < len(body) ||
		clientFrameLimit(equipment.ListPulsePoliciesOp, false) != MaxFrame {
		t.Fatal("wrong policy catalog response or request frame budget")
	}
}
