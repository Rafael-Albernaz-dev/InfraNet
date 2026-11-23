package ipc

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"infradesktop/internal/adapters/importfile"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/foundation"
	"infradesktop/internal/testsupport/jobprobe"
)

func TestIPCListsAndBulkUpdatesFiveHundredDevices(t *testing.T) {
	t.Parallel()
	j := newPPJourney(t)
	probe := prepareImportProbe(t, j)
	if !jobprobe.SetParser(j.svc, importfile.Parser{}) {
		t.Fatal("fixture parser unavailable")
	}
	client := j.client
	selectEmptyImportCompany(t, client)
	before := j.peer.Auth.Load()
	importFiveHundredForList(t, j)
	if probe.Calls.Load() != 500 {
		t.Fatal("contact count", probe.Calls.Load())
	}
	items := listFiveHundredForBulk(t, client)
	block := "Torre sintetica"
	q := Request{
		Op: "inventory.bulk-update", ExpectedProfile: client.profile, ExpectedActivation: client.activation,
		Equipment: &EquipmentInput{Operation: uuid.NewString(), Bulk: &equipment.BulkUpdate{Items: items, Block: &block}},
	}
	r := client.Call(context.Background(), q)
	if r.Code != foundation.OK || r.Data == nil ||
		r.Data.Equipment.BulkReceipt == nil || len(r.Data.Equipment.BulkReceipt.Items) != 500 {
		t.Fatal("bulk", r.Code)
	}
	for _, item := range r.Data.Equipment.BulkReceipt.Items {
		if item.Revision != 1 {
			t.Fatal("block changed revision", item.Revision)
		}
	}
	if j.peer.Auth.Load() != before {
		t.Fatal("listing or bulk initiated a connection")
	}
}
