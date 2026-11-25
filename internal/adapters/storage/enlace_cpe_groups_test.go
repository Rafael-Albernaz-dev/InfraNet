package storage

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"infradesktop/internal/modules/equipment"
)

func setEnlaceFixtureGroups(t *testing.T, f *enlaceFixture) (string, string) {
	t.Helper()
	apGroup, concentratorGroup := uuid.NewString(), uuid.NewString()
	code := f.j.st.UpdateEquipment(context.Background(), companyX, func(st *equipment.State) equipment.Code {
		st.Groups = append(st.Groups, equipment.Group{ID: apGroup, Name: "Torre de teste"},
			equipment.Group{ID: concentratorGroup, Name: "Central de teste"})
		for i := range st.Devices {
			if st.Devices[i].ID == f.aps[0] {
				st.Devices[i].GroupID = apGroup
			}
			if st.Devices[i].ID == f.target.Device.ID {
				st.Devices[i].GroupID = concentratorGroup
			}
		}
		return equipment.OK
	})
	if code != equipment.OK {
		t.Fatal(code)
	}
	return apGroup, concentratorGroup
}

func inheritedFixtureCPE(t *testing.T, f *enlaceFixture, id string) equipment.Device {
	t.Helper()
	for _, d := range f.devices(t) {
		if d.Role == equipment.RoleCPE && (id == "" || d.ID == id) {
			return d
		}
	}
	t.Fatal("linked CPE missing")
	return equipment.Device{}
}

func TestEnlacePopulatesAPGroupEvenOnAnExistingLink(t *testing.T) {
	f := newEnlaceFixture(t, 1)
	f.round()
	before := inheritedFixtureCPE(t, f, "")
	if before.GroupID != "" {
		t.Fatal("fixture already has a group")
	}
	want, _ := setEnlaceFixtureGroups(t, f)
	f.round()
	after := inheritedFixtureCPE(t, f, before.ID)
	if after.GroupID != want || after.Revision != before.Revision {
		t.Fatalf("inherited group and saved revision = %q/%d", after.GroupID, after.Revision)
	}
}

func TestEnlaceCreatesCPEWithTheAPGroup(t *testing.T) {
	f := newEnlaceFixture(t, 1)
	want, _ := setEnlaceFixtureGroups(t, f)
	f.round()
	if got := inheritedFixtureCPE(t, f, "").GroupID; got != want {
		t.Fatalf("new CPE group %q, want AP group %q", got, want)
	}
}

func TestManuallyRegisteredCPEInheritsAPGroupOnlyIfEmpty(t *testing.T) {
	for _, tc := range []struct {
		name     string
		hasGroup bool
	}{{"empty", false}, {"already assigned", true}} {
		t.Run(tc.name, func(t *testing.T) {
			f := newEnlaceFixture(t, 1)
			want, ownGroup := setEnlaceFixtureGroups(t, f)
			effect := savedCPEBindFixture(t, f)
			effect.Device.Fingerprint = "SHA256:synthetic"
			effect.Reading = &equipment.RadioReading{ID: uuid.NewString(), WirelessMAC: effect.Link.MAC, Perspective: "CPE"}
			ctx := context.Background()
			if code := f.j.st.UpdateEquipment(ctx, companyX, func(st *equipment.State) equipment.Code {
				registered := effect.Device
				if tc.hasGroup {
					registered.GroupID = ownGroup
				}
				st.Devices = append(st.Devices, registered)
				return equipment.OK
			}); code != equipment.OK {
				t.Fatal(code)
			}
			if code := f.j.st.SaveVerifiedCPEBind(ctx, companyX, effect); code != equipment.OK {
				t.Fatal(code)
			}
			if tc.hasGroup {
				want = ownGroup
			}
			if got := inheritedFixtureCPE(t, f, effect.Device.ID).GroupID; got != want {
				t.Fatalf("CPE group %q, want %q", got, want)
			}
		})
	}
}
