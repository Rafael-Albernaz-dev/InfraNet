package ipc

import (
	"context"
	"time"

	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/foundation"
)

// NewAIDiagnosticClient reserves one ordered relay for the life of a question.
func NewAIDiagnosticClient(runtimeDir, sessionDir, stateDir string, uid uint32, company string) *InspectClient {
	client := NewDesktopInspectClient(runtimeDir, sessionDir, stateDir, uid)
	client.PinAIDiagnosticCompany(company)
	return client
}

func (c *InspectClient) PinAIDiagnosticCompany(company string) {
	c.pinnedProfile = company
	if relay := c.transport.relay; relay != nil {
		c.transport.relay = &collectorClient{
			endpoint: relay.endpoint, command: relay.command, priority: relay.command,
			lanes: []*collectorLane{relay.command},
		}
	}
}

func (c *InspectClient) AIDiagnosticInventory(ctx context.Context) ([]equipment.Device, foundation.Code) {
	var devices []equipment.Device
	for cursor := 0; ; {
		res := c.authCall(ctx, Request{
			Op: "inventory.list", Equipment: &EquipmentInput{All: true, Cursor: cursor},
		})
		if res.Code != foundation.OK {
			return nil, res.Code
		}
		if res.Data == nil || res.Data.Equipment == nil {
			return nil, foundation.Unavailable
		}
		page := res.Data.Equipment
		devices = append(devices, page.Devices...)
		if page.Next == 0 {
			return devices, foundation.OK
		}
		cursor = page.Next
	}
}

func (c *InspectClient) AIDiagnosticSessions(ctx context.Context, deviceID string) ([]equipment.PPPEntry, foundation.Code) {
	var sessions []equipment.PPPEntry
	for cursor := ""; ; {
		res := c.authCall(ctx, Request{Op: "pppoe.ppp-list", PPPoE: &equipment.PPInput{
			DeviceID: deviceID, Cursor: cursor,
			PPPQuery: &equipment.PPPQuery{Screen: "sessions", PageSize: 200},
		}})
		if res.Code != foundation.OK {
			return nil, res.Code
		}
		if res.Data == nil || res.Data.PPPoE == nil {
			return nil, foundation.Unavailable
		}
		page := res.Data.PPPoE
		sessions = append(sessions, page.Entries...)
		if page.Next == "" {
			return sessions, foundation.OK
		}
		cursor = page.Next
	}
}

func (c *InspectClient) AIDiagnosticEvents(
	ctx context.Context, deviceID string, since time.Duration, kind string,
) ([]InspectEvent, foundation.Code) {
	view, code := c.inspectDiagnosticCall(ctx, "inspect.events", &InspectInput{
		DeviceID: deviceID, SinceSeconds: int64(since / time.Second), Kind: kind, Network: deviceID == "",
	})
	return view.Events, code
}

// AIDiagnosticLocalScope returns the locally authenticated scope used by the
// vault, which can differ from the company selected on a remote collector.
func (c *AccountClient) AIDiagnosticLocalScope(ctx context.Context) (string, string, foundation.Code) {
	if c.transport.relay != nil {
		return "", "", foundation.Denied
	}
	active := c.accountState()
	if active.ctx.Err() == nil && active.query.session != "" && active.query.profile != "" {
		return active.query.profile, active.query.activation, foundation.OK
	}
	res := c.Call(ctx, Request{Op: "access.bootstrap"})
	if res.Code == foundation.OK && res.Data != nil && res.Data.Authenticated && res.Data.Profile != "" {
		return res.Data.Profile, res.Data.Activation, foundation.OK
	}
	return "", "", foundation.Unauthenticated
}

func (c *InspectClient) AIDiagnosticEvent(ctx context.Context, id string) (*equipment.EventRow, foundation.Code) {
	res := c.authCall(ctx, Request{
		Op: "events.list", Events: &equipment.EventsInput{EventID: id, Limit: 1},
	})
	if res.Code != foundation.OK {
		return nil, res.Code
	}
	if res.Data == nil || res.Data.Events == nil || len(res.Data.Events.Rows) == 0 {
		return nil, foundation.Invalid
	}
	return &res.Data.Events.Rows[0], foundation.OK
}
