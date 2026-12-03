package ipc

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
	"infradesktop/internal/modules/access"
	"infradesktop/internal/modules/foundation"
)

const collectorExecutable = "/usr/lib/infradesktop/infradesktopd"
const collectorKeyFile = "authorized_keys"

func (r *collectorRelay) syncKeys(ctx context.Context, svc *access.Service) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	machines, invitations, code := svc.CollectorSSHIdentities(ctx)
	if code != access.OK {
		return errUnsafe
	}
	content, err := collectorKeyLines(machines, invitations)
	if err != nil {
		return err
	}
	if r.bootstrapAllowed(ctx, r.bootstrap.id) {
		expires := r.bootstrap.expires.UTC().Format("20060102150405Z")
		line, err := collectorKeyLine(r.bootstrap.id, r.bootstrap.key, "--bootstrap-machine", expires)
		if err != nil {
			return err
		}
		content += line
	}
	return replaceCollectorKeys(r.state, content)
}

func (r *collectorRelay) reconcileKeys(ctx context.Context, svc *access.Service) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			// ignored: retry on the next turn when a write fails.
			_ = r.syncKeys(ctx, svc)
		}
	}
}

func collectorKeyLines(machines []access.Machine, invites []access.Invitation) (string, error) {
	var keys strings.Builder
	for _, m := range machines {
		line, err := collectorKeyLine(m.ID, m.Key, "--machine", "")
		if err != nil {
			return "", err
		}
		keys.WriteString(line)
	}
	for _, invite := range invites {
		expires := invite.Expires.UTC().Format("20060102150405Z")
		line, err := collectorKeyLine(invite.ID, invite.Key, "--invite-machine", expires)
		if err != nil {
			return "", err
		}
		keys.WriteString(line)
	}
	return keys.String(), nil
}

func collectorKeyLine(id, publicKey, arg, expiry string) (string, error) {
	pub, err := collectorPublicKey(publicKey)
	if err != nil || !validRelayMachine(id) {
		return "", errUnsafe
	}
	trusted := fmt.Sprintf("restrict,command=\"%s %s %s\"", collectorExecutable, arg, id)
	if expiry != "" {
		trusted += ",expiry-time=\"" + expiry + "\""
	}
	return trusted + " " + string(ssh.MarshalAuthorizedKey(pub)), nil
}

func validMachinePublicKey(publicKey string) bool {
	// ignored: only parser acceptance is needed at this boundary.
	_, err := collectorPublicKey(publicKey)
	return err == nil
}

func (s *Server) redeemCollectorRelay(ctx context.Context, q Request, owner string) Response {
	pub, err := collectorPublicKey(q.MachineKey)
	if err != nil {
		return Response{Version: 1, RequestID: q.RequestID, Code: foundation.Invalid}
	}
	q.MachineKey = strings.TrimSpace(string(ssh.MarshalAuthorizedKey(pub)))
	return s.dispatchAccess(ctx, s.uid, q, owner)
}

func collectorPublicKey(publicKey string) (ssh.PublicKey, error) {
	// ignored: comments are unauthenticated metadata and never written to the server key file.
	pub, _, options, rest, err := ssh.ParseAuthorizedKey([]byte(publicKey))
	if err != nil || pub.Type() != ssh.KeyAlgoED25519 || len(options) != 0 || len(rest) != 0 {
		return nil, errUnsafe
	}
	return pub, nil
}

func replaceCollectorKeys(state, content string) error {
	path := filepath.Join(state, collectorKeyFile)
	if info, err := os.Lstat(path); err == nil && info.Mode().IsRegular() && info.Mode().Perm() == 0600 {
		if existing, err := os.ReadFile(path); err == nil && string(existing) == content {
			return nil
		}
	}
	f, err := os.CreateTemp(state, ".collector-keys-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.WriteString(content) // ignored: os.File reports a short write as an error.
	if err == nil {
		err = f.Sync()
	}
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	if err := os.Rename(f.Name(), path); err != nil {
		return err
	}
	directory, err := os.Open(state)
	if err != nil {
		return err
	}
	return errors.Join(directory.Sync(), directory.Close())
}

func allowedInvitation(invites []access.Invitation, id string) bool {
	for _, invitation := range invites {
		if invitation.ID == id && time.Now().Before(invitation.Expires) {
			return true
		}
	}
	return false
}

func (r *collectorRelay) importStaged(ctx context.Context, owner string, q Request) (CollectorResult, foundation.Code) {
	machine := r.bootstrap.machine()
	if q.Op != "collector.import-finish" {
		return r.transfer.importRequest(ctx, owner, q, machine, nil)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.transfer.importRequest(ctx, owner, q, machine, func() error {
		content, err := collectorKeyLines([]access.Machine{machine}, nil)
		if err != nil {
			return err
		}
		return replaceCollectorKeys(r.state, content)
	})
}
