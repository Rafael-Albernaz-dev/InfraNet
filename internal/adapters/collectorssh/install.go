package collectorssh

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
)

type Credentials struct {
	User, Password string
	UseAgent       bool
}

type Installer struct {
	client   *ssh.Client
	password string
	dir      string
	ticket   string
}

func (s Server) Installer(ctx context.Context, key ssh.PublicKey, credentials Credentials) (*Installer, error) {
	config := &ssh.ClientConfig{User: credentials.User, HostKeyCallback: ssh.FixedHostKey(key), HostKeyAlgorithms: hostAlgorithms(key)}
	if credentials.UseAgent {
		sock, err := (&net.Dialer{}).DialContext(ctx, "unix", os.ExpandEnv("$SSH_AUTH_SOCK"))
		if err != nil {
			return nil, err
		}
		defer sock.Close()
		config.Auth = []ssh.AuthMethod{ssh.PublicKeysCallback(agent.NewClient(sock).Signers)}
	} else {
		config.Auth = []ssh.AuthMethod{ssh.Password(credentials.Password)}
	}
	client, err := s.Open(ctx, config)
	if err != nil {
		return nil, err
	}
	var ticket [16]byte
	// ignored: crypto/rand fills the fixed buffer and aborts if system entropy fails.
	_, _ = rand.Read(ticket[:])
	id := hex.EncodeToString(ticket[:])
	return &Installer{client: client, password: credentials.Password, dir: "/tmp/infradesktop-" + id, ticket: id}, nil
}

func (i *Installer) Existing(ctx context.Context) (bool, error) {
	var out bytes.Buffer
	err := i.run(ctx, "if test -x /usr/lib/infradesktop/install-collector; then printf present; fi", nil, &out)
	return out.String() == "present", err
}

func (i *Installer) Stage(ctx context.Context, public string, progress func(int)) error {
	if err := i.run(ctx, "umask 077; mkdir -- "+i.dir, nil, io.Discard); err != nil {
		return err
	}
	if err := i.uploadBundle(ctx, "install-collector", nil); err != nil {
		return err
	}
	if err := i.uploadBundle(ctx, "infradesktop-coletor.deb", progress); err != nil {
		return err
	}
	if public == "" {
		return nil
	}
	return i.upload(ctx, "machine.pub", strings.NewReader(public+"\n"))
}

func (i *Installer) uploadBundle(ctx context.Context, name string, progress func(int)) error {
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	bundle := filepath.Join(filepath.Dir(executable), "..", "share", "infradesktop")
	f, err := os.Open(filepath.Join(bundle, name))
	if err != nil {
		return err
	}
	defer f.Close()
	if progress == nil {
		return i.upload(ctx, name, f)
	}
	info, err := f.Stat()
	if err != nil {
		return err
	}
	transfer := &packageTransfer{total: max(1, info.Size()), report: progress}
	if err := i.upload(ctx, name, io.TeeReader(f, transfer)); err != nil {
		return err
	}
	progress(100)
	return nil
}

type packageTransfer struct {
	total, sent int64
	report      func(int)
	previous    int
}

func (p *packageTransfer) Write(chunk []byte) (int, error) {
	p.sent += int64(len(chunk))
	percent := int(min(99, p.sent*100/p.total))
	if percent > p.previous {
		p.previous = percent
		p.report(percent)
	}
	return len(chunk), nil
}

func (i *Installer) upload(ctx context.Context, name string, body io.Reader) error {
	return i.run(ctx, "umask 077; cat > "+i.dir+"/"+name, body, io.Discard)
}

func (i *Installer) Install(ctx context.Context, report io.Writer) error {
	return i.sudo(ctx, " --app-fresh "+i.packagePath()+" "+i.dir+"/machine.pub "+i.ticket, report)
}

func (i *Installer) Update(ctx context.Context, report io.Writer) error {
	return i.sudo(ctx, " --app-update "+i.packagePath(), report)
}

func (i *Installer) Rollback(ctx context.Context) error {
	return i.sudo(ctx, " --app-rollback "+i.ticket, io.Discard)
}

func (i *Installer) Finish(ctx context.Context) error {
	return i.sudo(ctx, " --app-finish "+i.ticket, io.Discard)
}

func (i *Installer) packagePath() string { return i.dir + "/infradesktop-coletor.deb" }

func (i *Installer) sudo(ctx context.Context, args string, report io.Writer) error {
	command := " /usr/bin/python3 " + i.dir + "/install-collector" + args
	if i.password == "" {
		return i.run(ctx, "sudo -n --"+command, nil, report)
	}
	return i.run(ctx, "sudo -S -p '' --"+command, strings.NewReader(i.password+"\n"), report)
}

func (i *Installer) run(ctx context.Context, command string, in io.Reader, out io.Writer) error {
	session, err := i.client.NewSession()
	if err != nil {
		return err
	}
	defer session.Close()
	stop := context.AfterFunc(ctx, func() { session.Close() })
	defer stop()
	session.Stdin, session.Stdout, session.Stderr = in, out, io.Discard
	return session.Run(command)
}

func (i *Installer) Close(ctx context.Context) error {
	i.password = ""
	return errors.Join(i.run(ctx, "rm -f -- "+i.dir+"/machine.pub "+i.packagePath()+" "+i.dir+"/install-collector; rmdir -- "+i.dir,
		nil, io.Discard), i.client.Close())
}
