package collectorssh

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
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

// Link-time values belong to the packaged desktop binary.
var bundledInstallerSHA256, bundledCollectorSHA256 string

type Credentials struct {
	User, Password string
	UseAgent       bool
}

type Installer struct {
	client        *ssh.Client
	password      []byte
	dir           string
	ticket        string
	transaction   *privilegedSession
	machineDigest string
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
	return &Installer{client: client, password: []byte(credentials.Password), dir: "/tmp/infradesktop-" + id, ticket: id}, nil
}

func (i *Installer) Existing(ctx context.Context) (bool, error) {
	var out bytes.Buffer
	err := i.run(ctx, "if test -x /usr/lib/infradesktop/install-collector; then printf present; fi", nil, &out)
	return out.String() == "present", err
}

func (i *Installer) Stage(ctx context.Context, public string, progress func(int)) error {
	if !validBundleDigest(bundledInstallerSHA256) || !validBundleDigest(bundledCollectorSHA256) {
		return errors.New("collector package manifest missing or invalid")
	}
	if err := i.run(ctx, "umask 077; mkdir -- "+i.dir, nil, io.Discard); err != nil {
		return err
	}
	if err := i.uploadBundle(ctx, "install-collector", bundledInstallerSHA256, nil); err != nil {
		return err
	}
	if err := i.uploadBundle(ctx, "infradesktop-coletor.deb", bundledCollectorSHA256, progress); err != nil {
		return err
	}
	if public == "" {
		return nil
	}
	digest := sha256.Sum256([]byte(public + "\n"))
	i.machineDigest = hex.EncodeToString(digest[:])
	return i.upload(ctx, "machine.pub", strings.NewReader(public+"\n"))
}

func (i *Installer) uploadBundle(ctx context.Context, name, expected string, progress func(int)) error {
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
	var body io.Reader = f
	if progress != nil {
		info, err := f.Stat()
		if err != nil {
			return err
		}
		body = io.TeeReader(f, &packageTransfer{total: max(1, info.Size()), report: progress})
	}
	err = uploadVerifiedBundle(body, expected, func(stream io.Reader) error {
		return i.upload(ctx, name, stream)
	})
	if err == nil && progress != nil {
		progress(100)
	}
	return err
}

func uploadVerifiedBundle(body io.Reader, expected string, upload func(io.Reader) error) error {
	// Check the exact bytes sent by this PC before the caller can invoke sudo.
	digest := sha256.New()
	if err := upload(io.TeeReader(body, digest)); err != nil {
		return err
	}
	if hex.EncodeToString(digest.Sum(nil)) != expected {
		return errors.New("collector bundle digest does not match the manifest")
	}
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
	transaction, err := i.startCollectorPrivilege(ctx, "fresh", report)
	i.transaction = transaction
	return err
}

func (i *Installer) Update(ctx context.Context, report io.Writer) error {
	// ignored: an update closes its privileged session before returning.
	_, err := i.startCollectorPrivilege(ctx, "update", report)
	return err
}

func (i *Installer) Rollback(ctx context.Context) error {
	return i.finalizeCollector(ctx, "rollback")
}

func (i *Installer) Finish(ctx context.Context) error {
	return i.finalizeCollector(ctx, "finish")
}

func (i *Installer) packagePath() string { return i.dir + "/infradesktop-coletor.deb" }

func validBundleDigest(value string) bool {
	decoded, err := hex.DecodeString(value)
	return err == nil && len(decoded) == 32 && value == strings.ToLower(value)
}

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", `'"'"'`) + "'"
}

func (i *Installer) run(ctx context.Context, command string, in io.Reader, out io.Writer) error {
	return i.runWithStderr(ctx, command, in, out, io.Discard)
}

func (i *Installer) runWithStderr(ctx context.Context, command string, in io.Reader, out, stderr io.Writer) error {
	session, err := i.client.NewSession()
	if err != nil {
		return err
	}
	defer session.Close()
	stop := context.AfterFunc(ctx, func() { session.Close() })
	defer stop()
	session.Stdin, session.Stdout, session.Stderr = in, out, stderr
	return session.Run(command)
}

func (i *Installer) Close(ctx context.Context) error {
	clear(i.password)
	i.password = nil
	if i.transaction != nil {
		i.transaction.session.Close()
		i.transaction = nil
	}
	return errors.Join(i.run(ctx, "rm -f -- "+i.dir+"/machine.pub "+i.packagePath()+" "+i.dir+"/install-collector; rmdir -- "+i.dir,
		nil, io.Discard), i.client.Close())
}
