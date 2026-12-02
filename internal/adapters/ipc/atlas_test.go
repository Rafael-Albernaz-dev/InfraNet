package ipc

import (
	"context"
	"infradesktop/internal/modules/atlassync"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/foundation"
	"testing"
)

type stubAtlasService struct {
	linked bool
	lastEP string
}

func (s *stubAtlasService) Link(_ context.Context, _, endpoint, _ string) (atlassync.LinkStatus, equipment.Code) {
	s.linked = true
	s.lastEP = endpoint
	return atlassync.LinkStatus{
		Linked: true, CollectorID: "col_1", KeyID: "key_1",
		AccountName: "Provedor IPC", Endpoint: endpoint, State: "VINCULADO",
	}, equipment.OK
}

func (s *stubAtlasService) Unlink(_ context.Context, _ string) equipment.Code {
	s.linked = false
	return equipment.OK
}

func (s *stubAtlasService) Status(_ context.Context, _ string) (atlassync.LinkStatus, equipment.Code) {
	if !s.linked {
		return atlassync.LinkStatus{Linked: false, State: "NAO_VINCULADO"}, equipment.OK
	}
	return atlassync.LinkStatus{Linked: true, CollectorID: "col_1", KeyID: "key_1", State: "OK"}, equipment.OK
}

func TestAtlasIPCLinkStatusUnlinkAndLocalModeRejection(t *testing.T) {
	ctx := context.Background()
	fx := newInspectFixture(t)
	baseReq := func(op string, in *AtlasInput) Request {
		return Request{
			Op: op, ExpectedProfile: fx.companyID, ExpectedActivation: fx.uiClient.activation,
			Atlas: in,
		}
	}
	// ModeLocal: Atlas is not attached -> Unavailable.
	resp := fx.uiClient.Call(ctx, baseReq("atlas.status", &AtlasInput{}))
	if resp.Code != foundation.Unavailable {
		t.Fatalf("expected Unavailable when Atlas not attached (local mode), got %s", resp.Code)
	}
	// Non-loopback HTTP must be rejected at IPC validation.
	stub := &stubAtlasService{}
	AttachAtlas(fx.server, stub)
	resp = fx.uiClient.Call(ctx, baseReq("atlas.link", &AtlasInput{Endpoint: "http://192.0.2.1:8080", Invite: "atlasci_a_b"}))
	if resp.Code != foundation.Invalid {
		t.Fatalf("expected Invalid for non-loopback http, got %s", resp.Code)
	}
	// Collector mode: link -> status -> unlink.
	resp = fx.uiClient.Call(ctx, baseReq("atlas.link", &AtlasInput{Endpoint: "http://127.0.0.1:9000", Invite: "atlasci_a_b"}))
	if resp.Code != foundation.OK || resp.Data == nil || resp.Data.Atlas == nil || !resp.Data.Atlas.Status.Linked {
		t.Fatalf("atlas.link failed: %+v", resp)
	}
	resp = fx.uiClient.Call(ctx, baseReq("atlas.status", &AtlasInput{}))
	if resp.Code != foundation.OK || resp.Data.Atlas.Status.State != "OK" {
		t.Fatalf("atlas.status failed: %+v", resp)
	}
	resp = fx.uiClient.Call(ctx, baseReq("atlas.unlink", &AtlasInput{}))
	if resp.Code != foundation.OK || resp.Data.Atlas.Status.Linked {
		t.Fatalf("atlas.unlink failed: %+v", resp)
	}
}
