package ipc

import (
	"context"
	"encoding/json"
	"fmt"
	"infradesktop/internal/modules/access"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/foundation"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

type storedInspectSession struct {
	Session    string `json:"session"`
	Profile    string `json:"profile_id"`
	Activation string `json:"activation_id"`
	ExpiresAt  string `json:"expires_at,omitempty"`
}

type InspectDeviceSummary struct {
	ID              string  `json:"id"`
	Name            string  `json:"name"`
	Address         string  `json:"address"`
	Port            int     `json:"port"`
	Role            string  `json:"role"`
	Group           string  `json:"group,omitempty"`
	State           string  `json:"state"`
	Since           string  `json:"since,omitempty"`
	LastReadAt      string  `json:"last_read_at,omitempty"`
	LastError       string  `json:"last_error,omitempty"`
	LastErrorReason string  `json:"last_error_reason,omitempty"`
	LastErrorAt     string  `json:"last_error_at,omitempty"`
	Active          bool    `json:"active"`
	SubscriberCPE   bool    `json:"-"`
	LatencyMS       float64 `json:"latency_ms,omitempty"`
}

type InspectDeviceDetail struct {
	PulsePolicy *equipment.PulsePolicy `json:"pulse_policy,omitempty"`
	InspectDeviceSummary
	Model         string         `json:"model,omitempty"`
	Version       string         `json:"version,omitempty"`
	Uptime        string         `json:"uptime,omitempty"`
	LastReboot    string         `json:"last_reboot,omitempty"`
	CPU           *int           `json:"cpu,omitempty"`
	Counts        map[string]int `json:"counts"`
	RawSessions   []string       `json:"raw_sessions,omitempty"`
	RawClients    []string       `json:"raw_clients,omitempty"`
	MaskedClients []string       `json:"clients_masked,omitempty"`
}

type InspectReadReport struct {
	DeviceID   string         `json:"device_id"`
	DeviceName string         `json:"device_name"`
	Address    string         `json:"address"`
	Scope      string         `json:"scope"`
	Code       string         `json:"code"`
	Reason     string         `json:"reason,omitempty"`
	Stages     []InspectStage `json:"stages"`
	Counts     map[string]int `json:"counts"`
	Items      []string       `json:"items,omitempty"`
	// Series is filled only by the local "monitoring" scope.
	Series []InspectSeriesSummary `json:"series,omitempty"`
}

type InspectClient struct {
	terminalSessionOnly bool
	remoteOnly          bool
	desktopProfile      string
	pinnedProfile       string
	transport           *Client
	sessionDir          string
	clientStateDir      string
	session             string
	profile             string
	activation          string
	expiresAt           string
}

func NewInspectClient(runtimeDir, sessionDir, clientStateDir string, uid uint32) *InspectClient {
	if sessionDir == "" {
		sessionDir = os.Getenv("XDG_RUNTIME_DIR")
	}
	if sessionDir == "" {
		sessionDir = defaultInspectSessionDir(runtimeDir, uid)
	}
	return &InspectClient{
		transport:      NewClient(runtimeDir, uid),
		sessionDir:     sessionDir,
		clientStateDir: clientStateDir,
	}
}

func defaultInspectSessionDir(runtimeDir string, uid uint32) string {
	// Clients started by a desktop MCP host may omit XDG_RUNTIME_DIR.
	dir := filepath.Join("/run/user", strconv.FormatUint(uint64(uid), 10))
	if safeDir(dir, uid) == nil {
		return dir
	}
	return runtimeDir
}

// NewInspectReadOnlyClient uses only the session saved by the terminal inspector.
func NewInspectReadOnlyClient(runtimeDir, sessionDir string, uid uint32) *InspectClient {
	client := NewInspectClient(runtimeDir, sessionDir, "", uid)
	client.terminalSessionOnly = true
	return client
}

func (c *InspectClient) sessionPath() string {
	return filepath.Join(c.sessionDir, "infranet-inspect.session")
}

func (c *InspectClient) logoutMarkerPath() string {
	return filepath.Join(c.sessionDir, "infranet-inspect.logged_out")
}

func (c *InspectClient) exchange(ctx context.Context, q Request) Response {
	if c.remoteOnly {
		if c.transport.relay == nil {
			return Response{Code: foundation.Unavailable}
		}
		q.Capability = relayCapabilityPlaceholder
	} else {
		capToken, err := readCapability(c.transport.dir, c.transport.uid)
		if err != nil {
			return Response{Code: foundation.Unavailable}
		}
		q.Capability = capToken
	}
	id, err := RandomID()
	if err != nil {
		return Response{Code: foundation.Unavailable}
	}
	q.Version = 1
	q.ContractRevision = ProductRevision
	q.RequestID = id
	return c.transport.exchange(ctx, q)
}

func (c *InspectClient) loadSavedSession() bool {
	if c.remoteOnly {
		return false
	}
	p := c.sessionPath()
	st, err := privateFile(p, c.transport.uid, 0)
	if err != nil {
		return false
	}
	f, err := os.OpenFile(p, os.O_RDONLY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return false
	}
	defer f.Close()
	actual, err := f.Stat()
	if err != nil || !os.SameFile(st, actual) || actual.Size() > 4096 {
		return false
	}
	var saved storedInspectSession
	if json.NewDecoder(f).Decode(&saved) != nil || saved.Session == "" {
		return false
	}
	c.session, c.profile, c.activation, c.expiresAt = saved.Session, saved.Profile, saved.Activation, saved.ExpiresAt
	return true
}

func (c *InspectClient) saveSessionFile(r Response) error {
	if r.Data == nil || r.Data.Session == "" {
		return errUnsafe
	}
	exp := r.Data.Expires
	if c.remoteOnly {
		c.session, c.profile, c.activation, c.expiresAt = r.Data.Session, r.Data.Profile, r.Data.Activation, exp
		return nil
	}
	body, err := json.Marshal(storedInspectSession{
		Session: r.Data.Session, Profile: r.Data.Profile, Activation: r.Data.Activation, ExpiresAt: exp,
	})
	if err != nil {
		return err
	}
	if err := writePrivateFile(c.sessionDir, c.sessionPath(), ".inspect-session-", body, c.transport.uid); err != nil {
		return err
	}
	c.session, c.profile, c.activation, c.expiresAt = r.Data.Session, r.Data.Profile, r.Data.Activation, exp
	return nil
}

func (c *InspectClient) saveUpdatedSession(profile, activation string) error {
	if c.session == "" {
		return errUnsafe
	}
	exp := c.expiresAt
	if c.sessionDir != "" && !c.terminalSessionOnly && !c.remoteOnly {
		body, err := json.Marshal(storedInspectSession{
			Session: c.session, Profile: profile, Activation: activation, ExpiresAt: exp,
		})
		if err != nil {
			return err
		}
		if err := writePrivateFile(c.sessionDir, c.sessionPath(), ".inspect-session-", body, c.transport.uid); err != nil {
			return err
		}
	}
	c.profile, c.activation, c.expiresAt = profile, activation, exp
	return nil
}

func writePrivateFile(dir, target, prefix string, body []byte, uid uint32) error {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	st, err := os.Lstat(dir)
	if err != nil || !owned(st, uid) || st.Mode().Perm() != 0700 {
		return errUnsafe
	}
	f, err := os.CreateTemp(dir, prefix)
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err = f.Chmod(0600); err == nil {
		// ignored: write error is captured in err.
		_, err = f.Write(body)
	}
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), target)
}

func (c *InspectClient) ensureAuth(ctx context.Context) foundation.Code {
	if c.session != "" || c.loadSavedSession() {
		return foundation.OK
	}
	return c.resumeFromGrant(ctx)
}

func (c *InspectClient) resumeFromGrant(ctx context.Context) foundation.Code {
	if c.terminalSessionOnly {
		return foundation.Unauthenticated
	}
	// ignored: only file existence of the logout marker is checked.
	if _, err := os.Lstat(c.logoutMarkerPath()); err == nil && !c.remoteOnly {
		return foundation.Unauthenticated
	}
	if c.clientStateDir == "" || safeDir(c.clientStateDir, c.transport.uid) != nil {
		return foundation.Unauthenticated
	}
	token, err := readPrivateToken(c.clientStateDir, c.transport.uid)
	if err != nil {
		return foundation.Unauthenticated
	}
	r := c.exchange(ctx, Request{Op: "inspect.resume", Profile: c.desktopProfile, Inspect: &InspectInput{Grant: token}})
	if r.Code != foundation.OK {
		return r.Code
	}
	if c.saveSessionFile(r) != nil {
		return foundation.Unavailable
	}
	return foundation.OK
}

func (c *InspectClient) clearAndResume(ctx context.Context) bool {
	c.session, c.profile, c.activation, c.expiresAt = "", "", "", ""
	return c.resumeFromGrant(ctx) == foundation.OK
}

func (c *InspectClient) refreshSession(ctx context.Context) bool {
	if c.session == "" {
		return false
	}
	r := c.exchange(ctx, Request{Op: "inspect.status", Session: c.session, Inspect: &InspectInput{}})
	if r.Code != foundation.OK || r.Data == nil || !r.Data.Authenticated {
		return false
	}
	return c.saveUpdatedSession(r.Data.Profile, r.Data.Activation) == nil
}

func (c *InspectClient) authCall(ctx context.Context, q Request) Response {
	return c.authCallWithRetry(ctx, q, true)
}

func (c *InspectClient) authCallNoRetry(ctx context.Context, q Request) Response {
	return c.authCallWithRetry(ctx, q, false)
}

func (c *InspectClient) authCallWithRetry(ctx context.Context, q Request, retry bool) Response {
	if code := c.ensureAuth(ctx); code != foundation.OK {
		return Response{Code: code}
	}
	if !c.allowsDiagnosticProfile() {
		return Response{Code: foundation.ProfileChanged}
	}
	q.Session = c.session
	q.Profile = c.profile
	q.Activation = c.activation
	q.ExpectedProfile = c.profile
	q.ExpectedActivation = c.activation
	r := c.exchange(ctx, q)
	if r.Code == foundation.Unauthenticated && c.clearAndResume(ctx) && c.allowsDiagnosticProfile() {
		q.Session, q.Profile, q.Activation = c.session, c.profile, c.activation
		q.ExpectedProfile, q.ExpectedActivation = c.profile, c.activation
		r = c.exchange(ctx, q)
	}
	if r.Code == foundation.ProfileChanged && c.refreshSession(ctx) && retry && c.allowsDiagnosticProfile() {
		q.Profile, q.Activation = c.profile, c.activation
		q.ExpectedProfile, q.ExpectedActivation = c.profile, c.activation
		r = c.exchange(ctx, q)
	}
	return r
}

func (c *InspectClient) allowsDiagnosticProfile() bool {
	return c.pinnedProfile == "" || c.profile == c.pinnedProfile
}

func (c *InspectClient) Login(ctx context.Context, password string) foundation.Code {
	if c.remoteOnly {
		return foundation.Denied
	}
	if strings.TrimSpace(password) == "" {
		return foundation.Invalid
	}
	r := c.exchange(ctx, Request{Op: "inspect.login", Inspect: &InspectInput{Password: password}})
	if r.Code != foundation.OK {
		return r.Code
	}
	// ignored: removing absent logout marker is expected.
	_ = os.Remove(c.logoutMarkerPath())
	if c.saveSessionFile(r) != nil {
		return foundation.Unavailable
	}
	return foundation.OK
}

func (c *InspectClient) Logout(ctx context.Context) foundation.Code {
	if c.remoteOnly {
		return foundation.Denied
	}
	// ignored: loading existing session before logout is optional.
	_ = c.loadSavedSession()
	if c.session != "" {
		// ignored: server logout is best-effort alongside local file deletion.
		_ = c.exchange(ctx, Request{Op: "inspect.logout", Session: c.session, Inspect: &InspectInput{}})
	}
	c.session, c.profile, c.activation, c.expiresAt = "", "", "", ""
	// ignored: removing an already-absent session file is a no-op.
	_ = os.Remove(c.sessionPath())
	if c.sessionDir != "" {
		// ignored: logout marker creation is advisory when runtime dir exists.
		_ = writePrivateFile(c.sessionDir, c.logoutMarkerPath(), ".inspect-logout-", []byte("1"), c.transport.uid)
	}
	return foundation.OK
}

func (c *InspectClient) Status(ctx context.Context) (InspectStatus, foundation.Code) {
	// ignored: status works with or without an active inspector session.
	_ = c.ensureAuth(ctx)
	r := c.exchange(ctx, Request{Op: "inspect.status", Session: c.session, Inspect: &InspectInput{}})
	if r.Code == foundation.OK && r.Data != nil && !r.Data.Authenticated && c.clearAndResume(ctx) {
		r = c.exchange(ctx, Request{Op: "inspect.status", Session: c.session, Inspect: &InspectInput{}})
	}
	if r.Code != foundation.OK || r.Data == nil || r.Data.Inspect == nil || r.Data.Inspect.Status == nil {
		return InspectStatus{Service: "unavailable"}, r.Code
	}
	if r.Data.Authenticated && c.session != "" &&
		(r.Data.Profile != c.profile || r.Data.Activation != c.activation) {
		// ignored: best-effort sync of refreshed profile/activation to session file.
		_ = c.saveUpdatedSession(r.Data.Profile, r.Data.Activation)
	}
	return *r.Data.Inspect.Status, foundation.OK
}

func (c *InspectClient) Conns(ctx context.Context, raw bool) ([]InspectConn, foundation.Code) {
	// ignored: conns works even without account login; auth only enriches device names.
	_ = c.ensureAuth(ctx)
	r := c.exchange(ctx, Request{Op: "inspect.conns", Session: c.session, Inspect: &InspectInput{}})
	if r.Code != foundation.OK || r.Data == nil || r.Data.Inspect == nil {
		return nil, r.Code
	}
	conns := r.Data.Inspect.Conns
	if c.session != "" && access.ValidCompanyID(c.profile) {
		// ignored: groups and error maps are not needed to enrich connection device names.
		if devs, _, _, code := c.listRawDevices(ctx); code == foundation.OK {
			enrichConnDevices(conns, devs, raw)
		}
	}
	return conns, foundation.OK
}

func enrichConnDevices(conns []InspectConn, devs []equipment.Device, raw bool) {
	byID := map[string]equipment.Device{}
	cpeIndex := map[string]string{}
	n := 0
	for _, d := range devs {
		byID[d.ID] = d
		if d.CPELogin != nil {
			n++
			cpeIndex[d.ID] = fmt.Sprintf("cliente%02d", n)
		}
	}
	for i := range conns {
		if d, ok := byID[conns[i].DeviceID]; ok {
			if d.CPELogin != nil && !raw {
				conns[i].DeviceName = cpeIndex[d.ID]
				conns[i].Address = "redacted"
			} else {
				conns[i].DeviceName = d.Name
				conns[i].Address = d.Address
			}
		}
	}
}
