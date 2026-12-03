package presentation

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
	"infradesktop/internal/adapters/collectorssh"
	"infradesktop/internal/adapters/ipc"
	"infradesktop/internal/adapters/security"
	"infradesktop/internal/modules/access"
)

type CollectorInvitePreview struct {
	Code, Text, Company, Host, Fingerprint, User, Expires, VerificationCode string
	Port                                                                    uint16
}

func (a *App) CollectorPreviewInvite(text string) CollectorInvitePreview {
	ticket, code := access.ParseInviteTicket(text)
	out := CollectorInvitePreview{Code: string(code)}
	if code != access.OK {
		return out
	}
	if !time.Now().Before(ticket.Expires) {
		out.Code = string(access.InviteUnavailable)
		return out
	}
	out.Text, out.Company, out.Host, out.Port = text, ticket.Company, ticket.Host, ticket.Port
	out.VerificationCode = collectorVerificationCode(ticket.HostKey)
	out.Fingerprint, out.User, out.Expires = ticket.HostKey, ticket.User, ticket.Expires.Format(time.RFC3339)
	return out
}

func (a *App) CollectorReadInvite() CollectorInvitePreview {
	a.mu.Lock()
	picker, ctx := a.openDialog, a.ctx
	a.mu.Unlock()
	path, err := picker(ctx, openDialogOptions{
		Title: "Abrir arquivo de convite", Filters: []fileFilter{{DisplayName: "Texto", Pattern: "*.txt"}},
	})
	if err != nil {
		return CollectorInvitePreview{Code: "OPEN_UNAVAILABLE"}
	}
	if path == "" {
		return CollectorInvitePreview{Code: "CANCELLED"}
	}
	f, err := os.Open(path)
	if err != nil {
		return CollectorInvitePreview{Code: "OPEN_UNAVAILABLE"}
	}
	defer f.Close()
	body, err := io.ReadAll(io.LimitReader(f, 4097))
	if err != nil {
		return CollectorInvitePreview{Code: "OPEN_UNAVAILABLE"}
	}
	return a.CollectorPreviewInvite(string(body))
}

func (c *collectorDesktop) formatInvitation(user string, data *ipc.CollectorAccessView) string {
	site := c.config.Servers[c.config.ActiveCollector]
	company := c.config.Companies[c.config.SelectedCompany]
	if data.InviteUntil == nil {
		return ""
	}
	return access.FormatInviteTicket(access.InviteTicket{
		Company: company.Name, Host: site.Host, Port: site.Port, HostKey: site.Fingerprint,
		User: user, Code: data.Invite, Expires: *data.InviteUntil,
	})
}

func (a *App) joinTicket(raw, password string) Result {
	c := a.collector
	ticket, code := access.ParseInviteTicket(raw)
	if c == nil || code != access.OK {
		return Result{Code: string(access.Invalid)}
	}
	if !time.Now().Before(ticket.Expires) {
		return Result{Code: string(access.InviteUnavailable)}
	}
	server := ipc.DesktopCollector{Host: ticket.Host, Port: ticket.Port, Fingerprint: ticket.HostKey, User: ticket.User}
	addr := collectorssh.Server{Host: server.Host, Port: server.Port}
	if !c.acceptsHostFingerprint(addr, ticket.HostKey) {
		return Result{Code: "TRUST_CHANGED"}
	}
	ctx := a.ctx
	a.mu.Unlock()
	key, identityCode := confirmedCollectorKey(ctx, addr, ticket.HostKey)
	a.mu.Lock()
	if identityCode != "OK" {
		return Result{Code: identityCode}
	}
	id, err := c.pinSite(server, key)
	if err != nil {
		return Result{Code: "TRUST_CHANGED"}
	}
	return a.redeemTicket(c, id, server, ticket, password, key)
}

func (a *App) redeemTicket(
	c *collectorDesktop, id string, server ipc.DesktopCollector, ticket access.InviteTicket, password string, hostKey ssh.PublicKey,
) Result {
	endpoint, dir, err := ipc.RegisteredCollectorTarget(c.dir, id, server)
	if err != nil {
		return Result{Code: string(access.Invalid)}
	}
	code := strings.ToLower(strings.ReplaceAll(ticket.Code, "-", ""))
	stage, retry, err := invitationKeyStage(dir, code)
	if err != nil {
		return Result{Code: string(access.Unavailable)}
	}
	staging := endpoint
	staging.IdentityFile = filepath.Join(stage, filepath.Base(endpoint.IdentityFile))
	if retry {
		if result := a.confirmTicketPairing(c, id, server, staging, stage, password); result.Code == "OK" {
			return result
		}
	}
	if result := a.sendTicketRedemption(endpoint, stage, code, password, hostKey); result.Code != "OK" {
		if result.Code != string(access.Unavailable) && !retry {
			os.RemoveAll(stage)
		}
		return result
	}
	return a.confirmTicketPairing(c, id, server, staging, stage, password)
}

func invitationKeyStage(dir, code string) (string, bool, error) {
	digest := sha256.Sum256([]byte(code))
	stage := filepath.Join(dir, ".pairing-"+hex.EncodeToString(digest[:16]))
	if err := os.Mkdir(stage, 0700); err != nil {
		if !errors.Is(err, os.ErrExist) {
			return "", false, err
		}
		info, err := os.Lstat(stage)
		if err != nil || !info.IsDir() || info.Mode().Perm() != 0700 {
			return "", false, errors.New("invalid pending invitation stage")
		}
		return stage, true, nil
	}
	return stage, false, nil
}

func (a *App) confirmTicketPairing(
	c *collectorDesktop, id string, server ipc.DesktopCollector, staging ipc.CollectorEndpoint, dir, password string,
) Result {
	stageClient, err := ipc.NewCollectorAccountClient(staging, dir, c.uid)
	if err != nil {
		return Result{Code: string(access.Unavailable)}
	}
	defer stageClient.CloseCollectorRelay()
	proof := stageClient.Call(a.ctx, ipc.Request{Op: "access.login", Name: server.User, Password: password})
	if proof.Code != "OK" || proof.Data == nil || !proof.Data.Authenticated {
		return Result{Code: string(proof.Code)}
	}
	if err := os.Rename(staging.IdentityFile, filepath.Join(filepath.Dir(dir), filepath.Base(staging.IdentityFile))); err != nil {
		return Result{Code: string(access.Unavailable)}
	}
	defer os.RemoveAll(dir)
	client, err := c.siteClient(id, server)
	if err != nil {
		return Result{Code: string(access.Unavailable)}
	}
	return a.acceptTicketLogin(c, id, server, client, password)
}

func (a *App) sendTicketRedemption(endpoint ipc.CollectorEndpoint, stage, code, password string, hostKey ssh.PublicKey) Result {
	// ignored: redemption needs only the generated machine's public identity.
	_, public, err := collectorMachineKey(stage)
	if err != nil {
		return Result{Code: string(access.Unavailable)}
	}
	private, err := security.InvitationPrivateKey(code)
	if err != nil {
		return Result{Code: string(access.InviteUnavailable)}
	}
	defer clear(private)
	signer, err := ssh.NewSignerFromKey(private)
	if err != nil {
		return Result{Code: string(access.InviteUnavailable)}
	}
	name, err := os.Hostname()
	if err != nil || name == "" {
		name = "Computador"
	}
	ctx := a.ctx
	redeem := ipc.Request{Op: "access.invite-redeem", Invite: code, Password: password, MachineKey: public, Machine: name}
	return accountResult(withoutAppLock(a, func() ipcResponse {
		return ipc.RedeemCollectorInvitation(ctx, endpoint, signer, hostKey, redeem)
	}))
}

func (a *App) acceptTicketLogin(
	c *collectorDesktop, id string, server ipc.DesktopCollector, client *ipc.AccountClient, password string,
) Result {
	login := ipc.Request{Op: "access.login", Name: server.User, Password: password, Remember: true}
	result := accountResult(a.callOnClientLocked(a.ctx, client, login))
	if !result.Authenticated {
		client.CloseCollectorRelay()
		return result
	}
	if err := c.saveSite(c.withSite(id, server, result)); err != nil {
		client.CloseCollectorRelay()
		return Result{Code: string(access.Unavailable)}
	}
	client.CloseCollectorRelay()
	previous := c.loginResults
	next := make(map[string]collectorLoginResult, len(previous)+1)
	for registered, login := range previous {
		next[registered] = login
	}
	next[id] = collectorLoginResult{view: result, client: client}
	if c.detached == nil && a.client == c.local {
		next[""] = collectorLoginResult{view: Result{Companies: c.localCompanies}, client: c.local}
	}
	a.enterCompanyList(result, next)
	return *c.detached
}
