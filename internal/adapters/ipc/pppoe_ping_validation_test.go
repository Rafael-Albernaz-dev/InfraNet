package ipc

import (
	"encoding/json"
	"testing"

	"infradesktop/internal/modules/equipment"
)

func TestPingWindowAcceptsConcentratorOrExplicitAP(t *testing.T) {
	const id = "00000000-0000-4000-8000-000000000001"
	in := equipment.PPInput{DeviceID: id, Revision: 1, Operation: id, ObservationID: id, RowIDs: []string{id}}
	for _, tc := range []struct {
		name, scope, ap string
		want            bool
	}{
		{"concentrator", equipment.PingWindowScope, "", true},
		{"AP", equipment.PingWindowScope, id, true},
		{"AP on traffic", "traffic", id, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in.Scope, in.PingAP = tc.scope, tc.ap
			wire, err := json.Marshal(in)
			if err != nil {
				t.Fatal(err)
			}
			var raw map[string]json.RawMessage
			if err := json.Unmarshal(wire, &raw); err != nil {
				t.Fatal(err)
			}
			fields, valid := validatePPReadStart(in, raw)
			if accepted := valid && hasAllRequiredFields(raw, fields); accepted != tc.want {
				t.Fatalf("accepted=%t want=%t", accepted, tc.want)
			}
		})
	}
}
