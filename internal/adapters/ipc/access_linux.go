package ipc

import (
	"context"
	"crypto/subtle"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"github.com/google/uuid"

	"infradesktop/internal/adapters/ctxlock"
	"infradesktop/internal/modules/access"
	"infradesktop/internal/modules/foundation"
)

func ListenAccess(dir string, uid uint32, svc *access.Service, identity foundation.Status, closeState func() error) (*Server, error) {
	s, e := Listen(dir, uid, nil, identity)
	if e != nil {
		return nil, e
	}
	s.account = svc
	svc.SetResetProof(resetFileProof{dir: dir, uid: uid})
	s.closeState = closeState
	return s, nil
}
func (s *Server) dispatchCapability(ctx context.Context, uid uint32, q Request, peer, owner string) (Response, bool) {
	switch {
	case isDeviceLog(q.Op):
		return s.finishInspectAudit(uid, peer, q, s.dispatchDeviceLog(ctx, uid, q, owner)), true
	case isEvents(q.Op):
		return s.finishInspectAudit(uid, peer, q, s.dispatchEvents(ctx, uid, q, owner)), true
	case isMonitoringSeries(q.Op):
		return s.finishInspectAudit(uid, peer, q, s.dispatchMonitoringSeries(ctx, uid, q, owner)), true
	case isAIDiag(q.Op):
		return s.finishInspectAudit(uid, peer, q, s.dispatchAIDiag(ctx, uid, q, owner)), true
	case isAtlas(q.Op):
		return s.finishInspectAudit(uid, peer, q, s.dispatchAtlas(ctx, uid, q, owner)), true
	case isInspect(q.Op):
		return s.finishInspectAudit(uid, peer, q, s.dispatchInspect(ctx, uid, q, peer)), true
	case isConfig(q.Op):
		return s.finishInspectAudit(uid, peer, q, s.dispatchConfig(ctx, uid, q, owner)), true
	case isRadio(q.Op):
		return s.finishInspectAudit(uid, peer, q, s.dispatchRadio(ctx, uid, q, owner)), true
	case isPPPoE(q.Op):
		return s.finishInspectAudit(uid, peer, q, s.dispatchPPPoE(ctx, uid, q, owner)), true
	case isEquipment(q.Op):
		return s.finishInspectAudit(uid, peer, q, s.dispatchEquipment(ctx, uid, q, owner)), true
	default:
		return Response{}, false
	}
}
func (s *Server) dispatchAccess(ctx context.Context, uid uint32, q Request, owner string) Response {
	r := Response{Version: 1, RequestID: q.RequestID, Code: foundation.Invalid}
	peer := owner
	owner = s.resolveInspectOwner(q, owner)
	if s.localCollectionSuspended(ctx, q.Op) {
		r.Code = foundation.Unavailable
		return r
	}
	if resp, handled := s.dispatchCapability(ctx, uid, q, peer, owner); handled {
		s.recordCollectorRead(ctx, uid, q, owner, resp)
		return resp
	}
	if code := s.authorizeAccessRequest(q); code != foundation.OK {
		r.Code = code
		return r
	}
	s.reapSessionsFor(q)
	var brand access.Branding
	if q.Brand != nil {
		brand = access.Branding{Name: q.Brand.Name, Logo: q.Brand.Logo, Accent: q.Brand.Accent}
	}
	v, c := s.account.Handle(ctx, uid, accessCommand(q, owner, brand))
	if c == access.OK {
		c = s.publishCollectorAccountChange(ctx, q.Op)
	}
	r.Code = foundation.Code(c)
	if c != access.OK {
		if c == access.Unauthorized && v.ErrorReason == access.WrongPasswordReason {
			r.ErrorDetail = &ErrorDetail{Reason: access.WrongPasswordReason}
		}
		return s.finishInspectAudit(uid, peer, q, r)
	}
	d := accessData(v, s.identity.Instance, int64(time.Since(s.started)/time.Second))
	if s.equipment != nil {
		d.VaultAvailable = s.equipment.VaultAvailable()
	}
	if v.Brand != nil {
		d.Brand = &Branding{Name: v.Brand.Name, Logo: v.Brand.Logo, Accent: v.Brand.Accent}
	}
	for _, company := range v.Companies {
		d.Companies = append(d.Companies, Company{company.ID, company.Name})
	}
	r.Data = d
	return s.finishInspectAudit(uid, peer, q, r)
}

func (s *Server) authorizeAccessRequest(q Request) foundation.Code {
	if !isAccessOperation(q.Op) || (isCollectorAccessOperation(q.Op) && s.collector == nil) {
		return foundation.Invalid
	}
	if q.Op == "access.invite-redeem" && q.invitationID == "" {
		return foundation.Denied
	}
	if subtle.ConstantTimeCompare([]byte(q.Capability), []byte(s.capability)) != 1 {
		return foundation.Unauthenticated
	}
	return foundation.OK
}

func (s *Server) localCollectionSuspended(ctx context.Context, op string) bool {
	if s.collector != nil || s.collectorTransfer == nil || isAccessOperation(op) || op == "inspect.status" || isAIDiag(op) {
		return false
	}
	paused, code := s.account.CollectionPaused(ctx)
	return code != access.OK || paused
}

func (s *Server) publishCollectorAccountChange(ctx context.Context, op string) access.Code {
	if s.collector != nil && s.refreshCollectorAccess(ctx, op) != nil {
		return access.Unavailable
	}
	return access.OK
}

// AccountClient serializes client state, never exposes authorization tokens to JS.
type AccountClient struct {
	flow                              ctxlock.Mutex
	stateMu                           sync.Mutex
	active                            *accountCallState
	transport                         *Client
	relayGrant                        string
	dir, session, profile, activation string
	pendingCreation, pendingName      string
}

const relayCapabilityPlaceholder = "0000000000000000000000000000000000000000000000000000000000000000"

func NewAccountClient(runtime, dir string, uid uint32) *AccountClient {
	client := &AccountClient{transport: NewClient(runtime, uid), dir: dir}
	client.publishAccountState()
	return client
}
func (c *AccountClient) exchange(ctx context.Context, q Request) Response {
	if c.transport.relay != nil {
		q.Capability = relayCapabilityPlaceholder
		if q.Op == "access.login" {
			q.Remember = true
		}
	} else {
		cap, err := readCapability(c.transport.dir, c.transport.uid)
		if err != nil {
			return Response{Code: foundation.Unavailable}
		}
		q.Capability = cap
	}
	id, e := RandomID()
	if e != nil {
		return Response{Code: foundation.Unavailable}
	}
	q.ContractRevision = ProductRevision
	q.Version = 1
	q.RequestID = id
	r := c.transport.exchange(ctx, q)
	if r.Code == foundation.OK && (r.Data == nil || r.Data.ContractRevision != ProductRevision) {
		return Response{Code: foundation.Version}
	}
	if q.Op == "access.bootstrap" && r.Code == foundation.Invalid {
		return Response{Code: foundation.Version}
	}
	return r
}
func (c *AccountClient) callOrdered(ctx context.Context, q Request) Response {
	if q.Op == "access.bootstrap" {
		return c.bootstrap(ctx, q)
	}
	if q.Op == "company.create" && q.Operation == "" {
		if c.pendingCreation == "" || c.pendingName != q.Name {
			id, e := uuid.NewRandom()
			if e != nil {
				return Response{Code: foundation.Unavailable}
			}
			c.pendingCreation = id.String()
			c.pendingName = q.Name
		}
		q.Operation = c.pendingCreation
	}
	prevActivation := c.activation
	q.Session = c.session
	q.Profile = c.profile
	q.Activation = c.activation
	// Pre-auth fields are operation specific: do not leak a prior session into them.
	if preAuthOperation(q.Op) || collectorSessionlessOperation(q.Op) {
		q.Session, q.Profile, q.Activation = "", "", ""
	}
	r := c.exchange(ctx, q)
	if r.Code == foundation.Unauthenticated && !collectorSessionlessOperation(q.Op) {
		r = c.retryAfterResume(ctx, q, prevActivation, r)
	}
	if r.Code != foundation.OK {
		return r
	}
	return c.finishCall(ctx, q, r)
}
func (c *AccountClient) accept(r Response) {
	if r.Data == nil {
		return
	}
	if r.Data.Session != "" {
		c.session = r.Data.Session
	}
	if r.Data.Authenticated {
		c.profile = r.Data.Profile
		c.activation = r.Data.Activation
	}
}
func readPrivateToken(dir string, uid uint32) (string, error) {
	p := filepath.Join(dir, "remembered")
	if _, e := os.Lstat(p); os.IsNotExist(e) {
		return "", e
	}
	st, e := privateFile(p, uid, 0)
	if e != nil {
		return "", e
	}
	f, e := os.OpenFile(p, os.O_RDONLY|syscall.O_NOFOLLOW, 0)
	if e != nil {
		return "", e
	}
	defer f.Close()
	actual, e := f.Stat()
	if e != nil || !os.SameFile(st, actual) || actual.Size() != 64 {
		return "", errUnsafe
	}
	b := make([]byte, 64)
	n, e := f.Read(b)
	if e != nil || n != 64 {
		return "", errUnsafe
	}
	return string(b), nil
}
func (c *AccountClient) saveGrant(token string) error {
	if e := os.MkdirAll(c.dir, 0700); e != nil {
		return e
	}
	if e := safeDir(c.dir, c.transport.uid); e != nil {
		return e
	}
	f, e := os.CreateTemp(c.dir, ".remembered-")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	if e = f.Chmod(0600); e == nil {
		_, e = f.WriteString(token)
	}
	if e == nil {
		e = f.Sync()
	}
	ce := f.Close()
	if e != nil {
		return e
	}
	if ce != nil {
		return ce
	}
	if e = os.Rename(f.Name(), filepath.Join(c.dir, "remembered")); e != nil {
		return e
	}
	return syncDirectory(c.dir)
}
func syncDirectory(dir string) error {
	f, e := os.Open(dir)
	if e != nil {
		return e
	}
	defer f.Close()
	return f.Sync()
}
func (c *AccountClient) removeGrant() error {
	if _, e := os.Lstat(c.dir); os.IsNotExist(e) {
		return nil
	}
	if e := safeDir(c.dir, c.transport.uid); e != nil {
		return e
	}
	e := os.Remove(filepath.Join(c.dir, "remembered"))
	if os.IsNotExist(e) {
		return nil
	}
	if e != nil {
		return e
	}
	return syncDirectory(c.dir)
}

func collectorSessionlessOperation(op string) bool {
	return op == "collector.import-recover"
}
