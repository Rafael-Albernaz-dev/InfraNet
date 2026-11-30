package presentation

import (
	"encoding/pem"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/crypto/ssh"
	"infradesktop/internal/adapters/ipc"
	"infradesktop/internal/adapters/security"
)

type CollectorUsersView struct {
	Code string                   `json:"code"`
	Data *ipc.CollectorAccessView `json:"data,omitempty"`
}

func (a *App) CollectorUsers() CollectorUsersView {
	return a.collectorAccessCall(ipc.Request{Op: "access.collector-users"})
}

func (a *App) CollectorInvite(name, role string) CollectorUsersView {
	return a.collectorAccessCall(ipc.Request{Op: "access.user-invite", Name: name, Role: role})
}

func (a *App) CollectorChangeUser(action, user string) CollectorUsersView {
	switch action {
	case "invite-renew", "invite-cancel", "user-disable", "user-enable", "user-reset":
		return a.collectorAccessCall(ipc.Request{Op: "access." + action, User: user})
	}
	return CollectorUsersView{Code: "INVALID_REQUEST"}
}

func (a *App) CollectorRevokeMachine(id string) CollectorUsersView {
	return a.collectorAccessCall(ipc.Request{Op: "access.machine-revoke", Machine: id})
}

func (a *App) CollectorFinishPassword(password string) Result {
	return a.call(ipc.Request{Op: "access.finish-provisional", Password: password})
}

func (a *App) collectorAccessCall(q ipc.Request) CollectorUsersView {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.collector == nil || !a.collector.config.OnServer {
		return CollectorUsersView{Code: "DENIED"}
	}
	r := a.client.Call(a.ctx, q)
	out := CollectorUsersView{Code: string(r.Code)}
	if r.Data != nil {
		out.Data = r.Data.CollectorAccess
		if out.Data != nil && out.Data.Invite != "" {
			a.collector.inviteReceipt = out.Data.Invite
		}
	}
	return out
}

func (a *App) CollectorJoin(host, invite, password string) Result {
	a.mu.Lock()
	defer a.mu.Unlock()
	c := a.collector
	host = strings.TrimSpace(host)
	if c == nil || (c.config.OnServer && c.config.Host != host) {
		return Result{Code: "INVALID_REQUEST"}
	}
	if err := os.MkdirAll(c.dir, 0700); err != nil {
		return Result{Code: "SERVICE_UNAVAILABLE"}
	}
	stage, err := os.MkdirTemp(c.dir, ".collector-machine-")
	if err != nil {
		return Result{Code: "SERVICE_UNAVAILABLE"}
	}
	defer os.RemoveAll(stage)
	identity, public, err := collectorMachineKey(stage)
	if err != nil {
		return Result{Code: "SERVICE_UNAVAILABLE"}
	}
	invite = strings.ToLower(strings.ReplaceAll(strings.TrimSpace(invite), "-", ""))
	pair, err := a.redeemCollectorInvite(c, collectorInvitation{host, invite, password, public})
	if err != nil || pair.Code != "OK" || pair.Data == nil {
		return Result{Code: "INVITE_UNAVAILABLE"}
	}
	key, err := readCollectorPrivateKey(identity)
	if err != nil {
		return Result{Code: "SERVICE_UNAVAILABLE"}
	}
	defer clear(key)
	if err = writeCollectorFile(c.dir, filepath.Base(identity), key); err != nil {
		return Result{Code: "SERVICE_UNAVAILABLE"}
	}
	return a.finishCollectorJoin(c, host, filepath.Join(c.dir, filepath.Base(identity)), pair.Data.Name, password)
}

type collectorInvitation struct {
	host, code, password, public string
}

func (a *App) redeemCollectorInvite(c *collectorDesktop, invite collectorInvitation) (ipc.Response, error) {
	stage, err := os.MkdirTemp(c.dir, ".collector-invitation-")
	if err != nil {
		return ipc.Response{}, err
	}
	defer os.RemoveAll(stage)
	path, err := invitationIdentity(stage, invite.code)
	if err != nil {
		return ipc.Response{}, err
	}
	temp, err := c.remoteClient(invite.host, path)
	if err != nil {
		return ipc.Response{}, err
	}
	defer temp.CloseCollectorRelay()
	name, err := os.Hostname()
	if err != nil || name == "" {
		name = "Computador"
	}
	return temp.Call(a.ctx, ipc.Request{Op: "access.invite-redeem", Invite: invite.code,
		Password: invite.password, MachineKey: invite.public, Machine: name}), nil
}

func (a *App) finishCollectorJoin(c *collectorDesktop, host, identity, name, password string) Result {
	remote, err := c.remoteClient(host, identity)
	if err != nil {
		return Result{Code: "INVALID_REQUEST"}
	}
	next := c.config
	next.Host, next.OnServer = host, true
	if err := saveCollectorConfiguration(c.dir, next); err != nil {
		remote.CloseCollectorRelay()
		return Result{Code: "SERVICE_UNAVAILABLE"}
	}
	if c.remote != nil {
		c.remote.CloseCollectorRelay()
	}
	c.config, c.remote = next, remote
	a.client = remote
	r := remote.Call(a.ctx, ipc.Request{Op: "access.login", Name: name, Password: password, Remember: true})
	result := accountResult(r)
	result.CollectorHost = host
	return result
}

func invitationIdentity(dir, code string) (string, error) {
	private, err := security.InvitationPrivateKey(code)
	if err != nil {
		return "", err
	}
	defer clear(private)
	key, err := ssh.MarshalPrivateKey(private, "InfraNet invitation")
	if err != nil {
		return "", err
	}
	defer clear(key.Bytes)
	const name = "key"
	data := pem.EncodeToMemory(key)
	defer clear(data)
	err = writeCollectorFile(dir, name, data)
	return filepath.Join(dir, name), err
}

// CollectorSaveInvite saves only a received invitation, via the native picker.
func (a *App) CollectorSaveInvite() string {
	a.mu.Lock()
	if a.collector == nil || a.collector.inviteReceipt == "" || a.saving {
		a.mu.Unlock()
		return "SAVE_UNAVAILABLE"
	}
	code := a.collector.inviteReceipt
	picker, ctx := a.saveDialog, a.ctx
	a.saving = true
	a.mu.Unlock()
	path, err := picker(ctx, saveDialogOptions{
		Title:           "Salvar código de convite",
		DefaultFilename: "convite-infradesktop.txt",
		Filters:         []fileFilter{{DisplayName: "Texto (*.txt)", Pattern: "*.txt"}},
	})
	a.mu.Lock()
	defer a.mu.Unlock()
	defer func() { a.saving = false }()
	if err != nil || a.collector.inviteReceipt != code {
		return "SAVE_UNAVAILABLE"
	}
	if path == "" {
		return "CANCELLED"
	}
	return writePrivateText(path, code+"\n")
}

func (a *App) CollectorClearInvite() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.collector != nil {
		a.collector.inviteReceipt = ""
	}
}
