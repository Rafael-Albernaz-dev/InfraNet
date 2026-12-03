package collectorssh

import (
	"context"
	"errors"
	"io"
	"strings"

	"golang.org/x/crypto/ssh"
)

const pairingReady = "INFRANET_PAIRING_READY\n"

type privilegedSession struct {
	session *ssh.Session
	in      io.WriteCloser
	done    chan error
	ready   chan struct{}
	stderr  *collectorPrivilegeSignals
}

func (i *Installer) startCollectorPrivilege(ctx context.Context, action string, out io.Writer) (*privilegedSession, error) {
	defer func() {
		clear(i.password)
		i.password = nil
	}()
	if !validBundleDigest(bundledInstallerSHA256) || !validBundleDigest(bundledCollectorSHA256) {
		return nil, errors.New("collector package manifest missing or invalid")
	}
	command := " -- /usr/bin/python3 -I -c " + shellQuote(verifiedCollectorBundle) +
		" " + shellQuote(action) + " " + i.ticket + " " + bundledInstallerSHA256 + " " + bundledCollectorSHA256 +
		" " + shellQuote(i.machineDigest)
	run, err := i.openPrivilege(ctx, "sudo -n"+command, "", out)
	if err != nil {
		return nil, err
	}
	transaction, err := run.wait(ctx, action, nil)
	if err == nil || ctx.Err() != nil || len(i.password) == 0 || !sudoRequestsPassword(run.stderr.tail) {
		return transaction, err
	}
	prompt := "InfraNet-sudo-" + i.ticket + ":"
	run, err = i.openPrivilege(ctx, "sudo -S -p "+shellQuote(prompt)+command, prompt, out)
	if err != nil {
		return nil, err
	}
	return run.wait(ctx, action, i.password)
}

func sudoRequestsPassword(stderr string) bool {
	stderr = strings.TrimSpace(stderr)
	const message = "sudo: a password is required"
	return stderr == message || strings.HasSuffix(stderr, "\n"+message)
}

func (i *Installer) openPrivilege(
	ctx context.Context, command, prompt string, out io.Writer,
) (*privilegedSession, error) {
	session, err := i.client.NewSession()
	if err != nil {
		return nil, err
	}
	in, err := session.StdinPipe()
	if err != nil {
		return nil, errors.Join(err, session.Close())
	}
	run := &privilegedSession{session: session, in: in, done: make(chan error, 1), ready: make(chan struct{}, 1)}
	run.stderr = &collectorPrivilegeSignals{needle: prompt, signal: make(chan struct{}, 1), out: io.Discard}
	session.Stdout = &collectorPrivilegeSignals{needle: pairingReady, signal: run.ready, out: out}
	session.Stderr = run.stderr
	if err := session.Start("LC_ALL=C " + command); err != nil {
		return nil, errors.Join(err, session.Close())
	}
	stop := context.AfterFunc(ctx, func() { session.Close() })
	go func() {
		defer stop()
		run.done <- session.Wait()
	}()
	return run, nil
}

func (p *privilegedSession) wait(ctx context.Context, action string, password []byte) (*privilegedSession, error) {
	prompt := p.stderr.signal
	for {
		select {
		case err := <-p.done:
			return nil, err
		case <-p.ready:
			if action == "fresh" {
				return p, nil
			}
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-prompt:
			prompt = nil
			secret := make([]byte, len(password)+1)
			copy(secret, password)
			secret[len(password)] = '\n'
			_, err := p.in.Write(secret) // ignored: SSH channel reports an incomplete write as an error.
			clear(secret)
			clear(password)
			if err != nil {
				return nil, errors.Join(err, p.session.Close())
			}
		}
	}
}

func (i *Installer) finalizeCollector(ctx context.Context, action string) error {
	if i.transaction == nil {
		// ignored: finalization exits before returning from the session.
		_, err := i.startCollectorPrivilege(ctx, action, io.Discard)
		return err
	}
	transaction := i.transaction
	i.transaction = nil
	defer transaction.session.Close()
	// ignored: the complete command is fixed and an incomplete channel write returns an error.
	if _, err := io.WriteString(transaction.in, action+"\n"); err != nil {
		return err
	}
	select {
	case err := <-transaction.done:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

// SSH can split a sudo prompt across writes. Keep only a bounded tail and never forward stderr.
type collectorPrivilegeSignals struct {
	out          io.Writer
	needle, tail string
	signal       chan struct{}
}

func (s *collectorPrivilegeSignals) Write(chunk []byte) (int, error) {
	previous := s.tail
	tail := previous + string(chunk)
	if s.needle != "" && strings.Contains(tail, s.needle) {
		select {
		case s.signal <- struct{}{}:
		default:
		}
	}
	s.tail = tail[max(0, len(tail)-256):]
	return s.out.Write(chunk)
}
