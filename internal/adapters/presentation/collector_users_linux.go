package presentation

import (
	"encoding/pem"
	"path/filepath"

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
	a.accountMu.Lock()
	defer a.accountMu.Unlock()
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.collector == nil || !a.collector.config.OnServer {
		return CollectorUsersView{Code: "DENIED"}
	}
	if (q.Op == "access.user-invite" || q.Op == "access.invite-renew") &&
		a.collector.config.ActiveCollector == "" {
		return CollectorUsersView{Code: "SERVICE_UNAVAILABLE"}
	}
	r := a.callClientLocked(q)
	out := CollectorUsersView{Code: string(r.Code)}
	if r.Data != nil {
		out.Data = r.Data.CollectorAccess
		if out.Data != nil && out.Data.Invite != "" {
			name := q.Name
			if name == "" {
				name = q.User
			}
			out.Data.Invite = a.collector.formatInvitation(name, out.Data)
			a.collector.inviteReceipt = out.Data.Invite
		}
	}
	return out
}

func (a *App) CollectorJoin(host, invite, password string) Result {
	a.accountMu.Lock()
	defer a.accountMu.Unlock()
	a.mu.Lock()
	defer a.mu.Unlock()
	defer a.beginCompanyTransitionLocked()()
	if host != "" {
		return Result{Code: "INVALID_REQUEST"}
	}
	return a.joinTicket(invite, password)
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
		Title:           "Salvar arquivo de convite",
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
	return writePrivateText(path, code)
}

func (a *App) CollectorClearInvite() {
	a.accountMu.Lock()
	defer a.accountMu.Unlock()
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.collector != nil {
		a.collector.inviteReceipt = ""
	}
}
