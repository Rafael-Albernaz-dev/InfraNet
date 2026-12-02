package storage

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"infradesktop/internal/modules/equipment"
)

func TestEquipmentModSeqAdvancesOnSaveRadioLinkUnlinkAndInherit(t *testing.T) {
	t.Parallel()
	f := newEnlaceFixture(t, 1)
	ctx := context.Background()
	store := f.j.st
	row := f.observation.Rows[0]

	seq0 := store.EquipmentModSeq(companyX)
	f.round() // calls SaveRadioLink -> enrollRadioLinkCPE
	seq1 := store.EquipmentModSeq(companyX)
	if seq1 <= seq0 {
		t.Fatalf("SaveRadioLink did not advance EquipmentModSeq: before=%d after=%d", seq0, seq1)
	}

	links, code := store.RadioLinks(ctx, companyX, f.target.Device.ID, row.Login)
	if code != equipment.OK || len(links) != 1 {
		t.Fatalf("expected 1 link: code=%s len=%d", code, len(links))
	}
	link := links[0]

	// InheritEnlaceCPEGroups must advance EquipmentModSeq.
	seqBeforeInherit := store.EquipmentModSeq(companyX)
	if code := store.InheritEnlaceCPEGroups(ctx, companyX, []equipment.RadioLink{link}); code != equipment.OK {
		t.Fatalf("InheritEnlaceCPEGroups failed: %s", code)
	}
	seqAfterInherit := store.EquipmentModSeq(companyX)
	if seqAfterInherit <= seqBeforeInherit {
		t.Fatalf("InheritEnlaceCPEGroups did not advance EquipmentModSeq: before=%d after=%d", seqBeforeInherit, seqAfterInherit)
	}

	// UnlinkCPE must advance EquipmentModSeq.
	target, code := store.ReadPPTarget(ctx, companyX, link.CPE, false)
	if code != equipment.OK {
		t.Fatal(code)
	}
	pair := equipment.LinkBlock{Concentrator: link.Concentrator, Login: link.Login, CPE: link.CPE}
	req := equipment.CPEUnlink{Pair: pair, Revision: target.Device.Revision, Operation: uuid.NewString()}
	seqBeforeUnlink := store.EquipmentModSeq(companyX)
	if code := store.UnlinkCPE(ctx, companyX, req); code != equipment.OK {
		t.Fatalf("UnlinkCPE failed: %s", code)
	}
	seqAfterUnlink := store.EquipmentModSeq(companyX)
	if seqAfterUnlink <= seqBeforeUnlink {
		t.Fatalf("UnlinkCPE did not advance EquipmentModSeq: before=%d after=%d", seqBeforeUnlink, seqAfterUnlink)
	}

	// SaveRadioLink (relink) must advance EquipmentModSeq.
	source := equipment.PPInput{DeviceID: f.target.Device.ID, ObservationID: f.observation.ID, RowID: row.ID}
	link.Origin = "manual"
	seqBeforeSave := store.EquipmentModSeq(companyX)
	if code := store.SaveRadioLink(ctx, companyX, link, uuid.NewString(), source); code != equipment.OK {
		t.Fatalf("SaveRadioLink failed: %s", code)
	}
	seqAfterSave := store.EquipmentModSeq(companyX)
	if seqAfterSave <= seqBeforeSave {
		t.Fatalf("SaveRadioLink did not advance EquipmentModSeq: before=%d after=%d", seqBeforeSave, seqAfterSave)
	}
}

func TestEquipmentModSeqAdvancesOnCorrectCPELink(t *testing.T) {
	t.Parallel()
	f := newEnlaceFixture(t, 2)
	ctx := context.Background()
	oldRow, intended := f.observation.Rows[0], f.observation.Rows[1]
	cpe := f.target.Device
	cpe.ID, cpe.Role, cpe.Address, cpe.Fingerprint = uuid.NewString(), equipment.RoleCPE, oldRow.Address, "SHA256:cpe-seq-test"
	if code := f.j.st.UpdateEquipment(ctx, companyX, func(state *equipment.State) equipment.Code {
		state.Devices = append(state.Devices, cpe)
		return equipment.OK
	}); code != equipment.OK {
		t.Fatal(code)
	}
	old := equipment.RadioLink{
		Concentrator: f.target.Device.ID, Scope: equipment.PPScope, Login: oldRow.Login,
		CPE: cpe.ID, AP: f.aps[0], MAC: oldRow.Caller, BSSID: "02:00:00:ff:00:01", Interface: "wlan1",
		Origin: "manual", At: equipment.PPTime(f.service.Now()),
	}
	if code := f.j.st.SaveRadioLink(ctx, companyX, old, uuid.NewString(), equipment.PPInput{
		DeviceID: old.Concentrator, ObservationID: f.observation.ID, RowID: oldRow.ID,
	}); code != equipment.OK {
		t.Fatal(code)
	}
	saveCorrectionReadings(t, f, cpe, old, intended)
	oldRow.Address, intended.Address = intended.Address, cpe.Address
	f.publish(t, []equipment.PPRow{oldRow, intended})

	seqBefore := f.j.st.EquipmentModSeq(companyX)
	f.round() // calls CorrectCPELink
	seqAfter := f.j.st.EquipmentModSeq(companyX)
	if seqAfter <= seqBefore {
		t.Fatalf("CorrectCPELink did not advance EquipmentModSeq: before=%d after=%d", seqBefore, seqAfter)
	}
}

func TestAdoptCollectorAdvancesModSeqAndResetsCaches(t *testing.T) {
	t.Parallel()
	rootDir := t.TempDir()
	stagedDir := t.TempDir()
	if err := os.Chmod(rootDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(stagedDir, 0o700); err != nil {
		t.Fatal(err)
	}
	root, err := Open(rootDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { root.Close() })
	staged, err := Open(stagedDir)
	if err != nil {
		t.Fatal(err)
	}
	root.mu.Lock()
	root.unitID = companyX
	staged.unitID = companyX
	root.bumpEquipSeq()
	root.bumpEquipSeq()
	beforeSeq := root.equipSeq.Load()
	root.presenceCache = map[string]cachedPresence{"dev-1": {state: "ONLINE"}}
	root.lastPulseGC = time.Now()
	root.lastSamplePrune = time.Now()
	root.eventsClean = true
	root.adoptCollector(staged)
	afterSeq := root.equipSeq.Load()
	hasPresence := len(root.presenceCache) > 0
	hasPulseGC := !root.lastPulseGC.IsZero()
	hasSamplePrune := !root.lastSamplePrune.IsZero()
	eventsClean := root.eventsClean
	root.mu.Unlock()

	if afterSeq <= beforeSeq {
		t.Fatalf("adoptCollector did not advance EquipmentModSeq monotonically: before=%d after=%d", beforeSeq, afterSeq)
	}
	if hasPresence || hasPulseGC || hasSamplePrune || eventsClean {
		t.Fatalf("adoptCollector left stale caches: presence=%v pulseGC=%v samplePrune=%v eventsClean=%v",
			hasPresence, hasPulseGC, hasSamplePrune, eventsClean)
	}
}
