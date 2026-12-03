package ipc

import (
	"context"
	"errors"
	"infradesktop/internal/modules/access"
	"infradesktop/internal/modules/cfgbackup"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/foundation"
	"sync"
	"time"
)

// Client keeps all capability/session material outside JS and serializes only handshakes.
type Client struct {
	relay                         *collectorClient
	dir                           string
	uid                           uint32
	mu                            sync.Mutex
	auth                          chan struct{}
	session, activation, instance string
}

func NewClient(dir string, uid uint32) *Client {
	return &Client{dir: dir, uid: uid, auth: make(chan struct{}, 1)}
}
func (c *Client) reset() {
	c.mu.Lock()
	c.session = ""
	c.activation = ""
	c.instance = ""
	c.mu.Unlock()
}
func (c *Client) Call(ctx context.Context, op, label string) Response {
	ctx, cancel := context.WithTimeout(ctx, RequestBudget(op))
	defer cancel()
	if safeDir(c.dir, c.uid) != nil {
		return Response{Version: 1, Code: foundation.Unavailable}
	}
	select {
	case c.auth <- struct{}{}:
	case <-ctx.Done():
		return Response{Version: 1, Code: foundation.Deadline}
	}
	c.mu.Lock()
	needs := c.session == ""
	c.mu.Unlock()
	if needs {
		cap, e := readCapability(c.dir, c.uid)
		if e != nil {
			<-c.auth
			return Response{Version: 1, Code: foundation.Unavailable}
		}
		id, e := RandomID()
		if e != nil {
			<-c.auth
			return Response{Version: 1, Code: foundation.Unavailable}
		}
		r := c.exchange(ctx, Request{Version: 1, RequestID: id, Op: "handshake", Capability: cap, Profile: foundation.Profile})
		if r.Code != foundation.OK || r.Data == nil || r.Data.Session == "" {
			<-c.auth
			return r
		}
		c.mu.Lock()
		c.session = r.Data.Session
		c.activation = r.Data.Activation
		c.instance = r.Data.Instance
		c.mu.Unlock()
	}
	<-c.auth
	id, e := RandomID()
	if e != nil {
		return Response{Version: 1, Code: foundation.Unavailable}
	}
	c.mu.Lock()
	q := Request{Version: 1, RequestID: id, Op: op, Session: c.session, Activation: c.activation, Profile: foundation.Profile, Label: label}
	c.mu.Unlock()
	r := c.exchange(ctx, q)
	if r.Code == foundation.Unavailable || r.Code == foundation.Unauthenticated || r.Code == foundation.ProfileChanged {
		c.reset()
	}
	return r
}
func (c *Client) exchange(parent context.Context, q Request) Response {
	ctx, cancel := context.WithTimeout(parent, RequestBudget(q.Op))
	defer cancel()
	failure := func() Response {
		code := foundation.Unavailable
		deadline, _ := ctx.Deadline()
		if ctx.Err() != nil || !time.Now().Before(deadline) {
			code = foundation.Deadline
		}
		return Response{Version: 1, RequestID: q.RequestID, Code: code}
	}
	r, err := c.exchangeFrame(ctx, q)
	if err != nil {
		var relayError collectorTransportError
		if errors.As(err, &relayError) {
			return Response{Version: 1, RequestID: q.RequestID, Code: foundation.Code(relayError)}
		}
		if c.relay != nil && ctx.Err() == nil {
			return Response{Version: 1, RequestID: q.RequestID, Code: CollectorUnavailable}
		}
		return failure()
	}
	if r.Code == foundation.Code(equipment.ImportSecret) {
		r.Data = nil
		return r
	}

	if isConfig(q.Op) && cfgbackup.ResultCode(equipment.Code(r.Code)) {
		r.Data = nil
		return r
	}
	switch r.Code {
	case foundation.Code("CREDENTIAL_IN_USE"), foundation.Code(equipment.RadioCodeSSHAuthMethodUnsupported),
		foundation.Code(equipment.APRegistrationTimeout), foundation.Code(equipment.APRegistrationUnreachable),
		foundation.Code(equipment.APRegistrationAuthFailed), foundation.Code(equipment.APRegistrationFailed):
		r.Data = nil
	case foundation.OK:
		if r.Data == nil {
			return failure()
		}
	case foundation.Code(access.InviteUnavailable):
		r.Data = nil
	case foundation.Invalid, foundation.Version, foundation.Unauthenticated, foundation.Denied, foundation.ProfileChanged, foundation.Deadline, foundation.Busy, foundation.Unavailable, "ACCOUNT_EXISTS", "TRY_LATER", "BRAND_NAME_INVALID", "BRAND_LOGO_INVALID", "BRAND_ACCENT_INVALID", "REVISION_CONFLICT", "VAULT_UNAVAILABLE", "CREDENTIAL_NOT_FOUND", "DEVICE_INACTIVE", "TRUST_REQUIRED", "TRUST_CHANGED", "LIMIT_EXCEEDED", "CANCELLED", "PARTIAL", "COLLECTOR_DEFECT", "JOB_INTERRUPTED", "REMOTE_AUTH_FAILED", "REMOTE_PERMISSION_DENIED", "UNSUPPORTED", "CONNECT_FAILED", "SSH_NEGOTIATION_FAILED", "SSH_CONNECTION_LOST", "PERSISTENCE_FAILED", "DEVICE_NAME_INVALID", "DEVICE_ADDRESS_INVALID", "DEVICE_PORT_INVALID", "CREDENTIAL_ALIAS_INVALID", "CREDENTIAL_USER_INVALID", "CREDENTIAL_SECRET_INVALID", "OBSERVATION_UNAVAILABLE", "OBSERVATION_INCOMPATIBLE", "CURSOR_INVALID", "PING_READING_STALE", "PING_CONTEXT_UNAVAILABLE", "PING_SESSION_CHANGED", "PING_OFFLINE", "RADIO_SESSION_OFFLINE", "RADIO_CPE_UNREACHABLE", "RADIO_LINK_REQUIRED", "RADIO_LINK_UNCONFIRMED", "RADIO_FAMILY_CONFIRMATION_REQUIRED", "RADIO_LIVE_COST_REQUIRED", "RADIO_LIVE_ABORTED", "RADIO_WINDOW_ENDED", "RADIO_LOAD_UNAVAILABLE":
		r.Data = nil
	default:
		return failure()
	}
	return r
}
