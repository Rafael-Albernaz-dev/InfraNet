package ipc

import (
	"context"
	"infradesktop/internal/modules/access"
	"infradesktop/internal/modules/foundation"
	"os"
)

func (c *AccountClient) resumeFromGrant(ctx context.Context) (Response, bool) {
	if c.relayGrant != "" {
		r := c.exchange(ctx, Request{Op: "access.resume", Grant: c.relayGrant})
		if r.Code == foundation.OK {
			c.accept(r)
		}
		if r.Code == foundation.Unauthenticated {
			c.relayGrant = ""
			return Response{}, false
		}
		return r, true
	}
	if safeDir(c.dir, c.transport.uid) != nil {
		return Response{}, false
	}
	token, e := readPrivateToken(c.dir, c.transport.uid)
	if e != nil {
		if !os.IsNotExist(e) {
			return Response{Code: foundation.Unavailable}, true
		}
		return Response{}, false
	}
	r := c.exchange(ctx, Request{Op: "access.resume", Grant: token})
	if r.Code == foundation.OK {
		c.accept(r)
		// ignored: grant file already holds the resumed token; rewriting refreshes its mtime.
		_ = c.saveGrant(token)
		return r, true
	}
	if r.Code != foundation.Unauthenticated {
		return r, true
	}
	return Response{}, false
}

func (c *AccountClient) bootstrap(ctx context.Context, q Request) Response {
	if c.session != "" {
		r := c.exchange(ctx, Request{Op: "access.snapshot", Session: c.session, Profile: c.profile, Activation: c.activation})
		if r.Code == foundation.OK {
			return r
		}
		if r.Code != foundation.Unauthenticated && r.Code != foundation.ProfileChanged {
			return r
		}
		c.session = ""
	}
	// A token is read only from an owner-only regular file after directory validation.
	if r, handled := c.resumeFromGrant(ctx); handled {
		return r
	}
	return c.exchange(ctx, q)
}

func (c *AccountClient) retryAfterResume(
	ctx context.Context, q Request, prevActivation string, r Response,
) Response {
	if r.Code != foundation.Unauthenticated || preAuthOperation(q.Op) {
		return r
	}
	if r.ErrorDetail != nil && r.ErrorDetail.Reason == access.WrongPasswordReason {
		return r
	}
	resumed, ok := c.resumeFromGrant(ctx)
	if !ok || resumed.Code != foundation.OK || !retryableAfterResume(q) {
		return r
	}
	q.Session = c.session
	q.Profile = c.profile
	q.Activation = c.activation
	if q.ExpectedProfile != "" && q.ExpectedProfile == c.profile &&
		q.ExpectedActivation != "" && q.ExpectedActivation == prevActivation {
		q.ExpectedActivation = c.activation
	}
	return c.exchange(ctx, q)
}

func retryableAfterResume(q Request) bool {
	switch q.Op {
	case "access.snapshot", "access.collector-users", "company.brand-get",
		"inventory.list", "inventory.get", "inventory.groups", "inventory.counters",
		"inventory.register-status", "inventory.enroll-status",
		"inventory.import-status", "inventory.table-preference-get",
		"credential.list",
		"device.query-start", "device.query-status", "device.query-cancel",
		"pppoe.collect-start", "pppoe.collect-status", "pppoe.collect-cancel",
		"pppoe.current", "pppoe.observation-get", "pppoe.sessions-list",
		"pppoe.session-get", "pppoe.reference-list", "pppoe.compare",
		"pppoe.export-page", "pppoe.diagnostic-start", "pppoe.diagnostic-status",
		"pppoe.diagnostic-cancel", "pppoe.diagnostic-current", "pppoe.diagnostic-list",
		"pppoe.context-counts", "pppoe.read-start", "pppoe.read-status",
		"pppoe.read-cancel", "pppoe.read-page", "pppoe.monitor-current",
		"pppoe.read-stop", "pppoe.session-history", "pppoe.ppp-list", "pppoe.summary",
		"radio.ap-station-signals", "radio.current", "radio.status", "radio.cancel",
		"radio.link-current", "radio.index-current", "radio.interface-aps", "radio.enlace",
		"config.list", "config.compare", "config.download",
		"events.list", "log.list", "log.read",
		"monitoring.series", "monitoring.interfaces", "monitoring.availability",
		"monitoring.ap-capacity", "monitoring.log-analysis":
		return true
	case "radio.start":
		return q.Radio != nil && q.Radio.Bind == nil
	default:
		return false
	}
}
func preAuthOperation(op string) bool {
	switch op {
	case "access.login", "access.register", "access.recover", "access.reset-begin", "access.reset-complete",
		"access.check-issued", "access.ack-issued", "access.invite-redeem",
		"collector.import-start", "collector.import-chunk", "collector.import-finish", collectorInitializeOp:
		return true
	default:
		return false
	}
}
func (c *AccountClient) finishCall(ctx context.Context, q Request, r Response) Response {
	if q.Op == "access.logout" || q.Op == "access.recover" || q.Op == "access.reset-complete" {
		c.session = ""
		c.relayGrant = ""
		c.profile = ""
		c.activation = ""
		if e := c.removeGrant(); e != nil && q.Op != "access.recover" && q.Op != "access.reset-complete" {
			return Response{Code: foundation.Unavailable}
		}
	}
	if r.Data != nil && r.Data.Grant != "" {
		if e := c.keepGrant(q, r.Data.Grant); e != nil {
			// Durable token storage failed. Revoke the newly created grant, report failure.
			c.accept(r)
			_ = c.exchange(ctx, Request{Op: "access.logout", Session: c.session, Profile: c.profile, Activation: c.activation})
			c.session = ""
			return Response{Code: foundation.Unavailable}
		}
	}
	if q.Op == "access.login" && !q.Remember {
		if e := c.removeGrant(); e != nil {
			return Response{Code: foundation.Unavailable}
		}
	}
	if q.Op == "company.create" {
		c.pendingCreation = ""
		c.pendingName = ""
	}
	c.accept(r)
	return r
}

func (c *AccountClient) keepGrant(q Request, grant string) error {
	if c.transport.relay != nil && q.Op == "access.login" && !q.Remember {
		c.relayGrant = grant
		return nil
	}
	c.relayGrant = ""
	return c.saveGrant(grant)
}
