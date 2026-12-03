package ipc

import (
	"context"
	"infradesktop/internal/modules/access"
	"infradesktop/internal/modules/atlassync"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/foundation"
	"os"
	"testing"
)

type stubAtlasService struct {
	linked    bool
	lastEP    string
	lastActor string
}

func (s *stubAtlasService) LinkAs(_ context.Context, _, endpoint, _, actor string) (atlassync.LinkStatus, equipment.Code) {
	s.linked = true
	s.lastEP = endpoint
	s.lastActor = actor
	return atlassync.LinkStatus{
		Linked: true, CollectorID: "col_1", KeyID: "key_1",
		AccountName: "Provedor IPC", Endpoint: endpoint, LinkedBy: actor, State: "VINCULADO",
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

func provisionTechAtlasSession(
	t *testing.T, ctx context.Context, fx *inspectFixture,
) (string, string, string) {
	t.Helper()
	invResp := fx.uiClient.exchange(ctx, Request{
		Op: "access.user-invite", Session: fx.uiClient.session,
		Profile: fx.companyID, Activation: fx.uiClient.activation,
		Name: "tecnico01", Role: string(access.RoleTechnician),
	})
	if invResp.Code != foundation.OK || invResp.Data == nil ||
		invResp.Data.CollectorAccess == nil || invResp.Data.CollectorAccess.Invite == "" {
		t.Fatalf("user-invite failed: %+v", invResp)
	}
	owner, err := processOwner(int32(os.Getpid()))
	if err != nil {
		t.Fatal(err)
	}
	tech, code := fx.server.account.Handle(ctx, fx.server.uid, access.Command{
		Op: "access.invite-redeem", Invite: invResp.Data.CollectorAccess.Invite,
		Password: "TechPassword123!", Owner: owner, Machine: "tech-pc",
		MachineKey: "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAITestTechKey",
	})
	if code != access.OK || tech.Session == "" {
		t.Fatalf("invite-redeem failed: %s", code)
	}
	sel, code := fx.server.account.Handle(ctx, fx.server.uid, access.Command{
		Op: "company.select", Session: tech.Session, Owner: owner,
		Profile: tech.Profile, Activation: tech.Activation, Name: fx.companyID,
	})
	if code != access.OK || sel.Activation == "" {
		t.Fatalf("company.select failed: %s", code)
	}
	return tech.Session, sel.Activation, owner
}

func TestAtlasIPCTechnicianCanReadStatusButCannotLinkOrUnlink(t *testing.T) {
	ctx := context.Background()
	fx := newInspectFixture(t)
	if err := fx.server.EnableCollectorRelay(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	AttachAtlas(fx.server, &stubAtlasService{linked: true})
	session, act, owner := provisionTechAtlasSession(t, ctx, fx)
	techReq := func(op string, in *AtlasInput) Request {
		return Request{
			Op: op, Capability: fx.server.capability, Session: session,
			Profile: fx.companyID, Activation: act,
			ExpectedProfile: fx.companyID, ExpectedActivation: act, Atlas: in,
		}
	}
	resp := fx.server.dispatchAtlas(ctx, fx.server.uid, techReq("atlas.status", &AtlasInput{}), owner)
	if resp.Code != foundation.OK || resp.Data == nil || resp.Data.Atlas == nil || !resp.Data.Atlas.Status.Linked {
		t.Fatalf("technician atlas.status should succeed, got %+v", resp)
	}
	linkIn := &AtlasInput{Endpoint: "http://127.0.0.1:9000", Invite: "atlasci_a_b"}
	resp = fx.server.dispatchAtlas(ctx, fx.server.uid, techReq("atlas.link", linkIn), owner)
	if resp.Code != foundation.Unauthenticated {
		t.Fatalf("technician atlas.link must return Unauthenticated, got %s", resp.Code)
	}
	resp = fx.server.dispatchAtlas(ctx, fx.server.uid, techReq("atlas.unlink", &AtlasInput{}), owner)
	if resp.Code != foundation.Unauthenticated {
		t.Fatalf("technician atlas.unlink must return Unauthenticated, got %s", resp.Code)
	}
}
