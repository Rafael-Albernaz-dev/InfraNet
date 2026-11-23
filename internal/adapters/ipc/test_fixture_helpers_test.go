package ipc

import (
	"bytes"
	"context"
	"crypto/subtle"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/argon2"
	"infradesktop/internal/adapters/security"
	"infradesktop/internal/adapters/storage"
	"infradesktop/internal/modules/access"
)

type cryptoCacheKey struct {
	password string
	salt     [16]byte
}

type cachedCrypto struct {
	mu       sync.RWMutex
	hashes   map[string]access.Verifier
	verifies map[cryptoCacheKey][]byte
}

var testCrypto = &cachedCrypto{
	hashes:   map[string]access.Verifier{},
	verifies: map[cryptoCacheKey][]byte{},
}

func cloneVerifier(v access.Verifier) access.Verifier {
	v.Salt = append([]byte(nil), v.Salt...)
	v.Hash = append([]byte(nil), v.Hash...)
	return v
}

func (c *cachedCrypto) Hash(password string) (access.Verifier, access.Code) {
	c.mu.RLock()
	cached, ok := c.hashes[password]
	c.mu.RUnlock()
	if ok {
		return cloneVerifier(cached), access.OK
	}
	v, code := (security.Crypto{}).Hash(password)
	if code != access.OK {
		return v, code
	}
	var salt [16]byte
	copy(salt[:], v.Salt)
	c.mu.Lock()
	if existing, exists := c.hashes[password]; exists {
		c.mu.Unlock()
		return cloneVerifier(existing), access.OK
	}
	c.hashes[password] = cloneVerifier(v)
	c.verifies[cryptoCacheKey{password: password, salt: salt}] = append([]byte(nil), v.Hash...)
	c.mu.Unlock()
	return v, access.OK
}

func (c *cachedCrypto) Verify(password string, v access.Verifier) bool {
	if v.Algorithm != "argon2id-v19" || v.Memory != 19456 || v.Iterations != 2 ||
		v.Parallelism != 1 || len(v.Salt) != 16 || len(v.Hash) != 32 {
		return false
	}
	var salt [16]byte
	copy(salt[:], v.Salt)
	key := cryptoCacheKey{password: password, salt: salt}
	c.mu.RLock()
	cached, ok := c.verifies[key]
	c.mu.RUnlock()
	if ok {
		return subtle.ConstantTimeCompare(cached, v.Hash) == 1
	}
	h := argon2.IDKey([]byte(password), v.Salt, v.Iterations, v.Memory, v.Parallelism, 32)
	c.mu.Lock()
	if _, exists := c.verifies[key]; !exists {
		c.verifies[key] = append([]byte(nil), h...)
	}
	c.mu.Unlock()
	return subtle.ConstantTimeCompare(h, v.Hash) == 1
}

func (c *cachedCrypto) Token() (string, access.Code) { return (security.Crypto{}).Token() }
func (c *cachedCrypto) Digest(v string) []byte       { return (security.Crypto{}).Digest(v) }
func (c *cachedCrypto) Equal(a, b []byte) bool       { return (security.Crypto{}).Equal(a, b) }

type ipcTemplateState struct {
	once            sync.Once
	root            string
	ppStateDir      string
	inspectStateDir string
	err             error
}

var ipcTemplates ipcTemplateState

func TestMain(m *testing.M) {
	code := m.Run()
	if ipcTemplates.root != "" {
		os.RemoveAll(ipcTemplates.root)
	}
	os.Exit(code)
}

func initIPCTemplates() {
	ipcTemplates.once.Do(func() {
		root, err := os.MkdirTemp("", "id-ipc-tmpl-")
		if err != nil {
			ipcTemplates.err = err
			return
		}
		if err = os.Chmod(root, 0700); err != nil {
			ipcTemplates.err = err
			return
		}
		ipcTemplates.root = root
		ppDir := filepath.Join(root, "pp-state")
		if err = buildCompanyStateTemplate(ppDir, "synthetic", "synthetic PPPoE password", "pp-active", "Synthetic PPPoE"); err != nil {
			ipcTemplates.err = err
			return
		}
		inspectDir := filepath.Join(root, "inspect-state")
		if err = buildCompanyStateTemplate(inspectDir, "tech", "isolated-inspect-password", "activation", "ISP Test"); err != nil {
			ipcTemplates.err = err
			return
		}
		ipcTemplates.ppStateDir = ppDir
		ipcTemplates.inspectStateDir = inspectDir
	})
}

func buildCompanyStateTemplate(dir, user, password, activation, companyName string) error {
	if err := os.Mkdir(dir, 0700); err != nil {
		return err
	}
	st, err := storage.Open(dir)
	if err != nil {
		return err
	}
	svc := access.New(st, testCrypto, time.Now, uint32(os.Getuid()), activation, st)
	ctx := context.Background()
	if _, code := svc.Handle(ctx, uint32(os.Getuid()), access.Command{
		Op: "access.register", Name: user, Password: password,
	}); code != access.OK {
		st.Close()
		return os.ErrInvalid
	}
	login, code := svc.Handle(ctx, uint32(os.Getuid()), access.Command{
		Op: "access.login", Owner: "tmpl", Name: user, Password: password,
	})
	if code != access.OK {
		st.Close()
		return os.ErrInvalid
	}
	companyID := uuid.NewString()
	if _, code = svc.Handle(ctx, uint32(os.Getuid()), access.Command{
		Op: "company.create", Owner: "tmpl", Session: login.Session,
		Activation: login.Activation, Operation: companyID, Name: companyName,
	}); code != access.OK {
		st.Close()
		return os.ErrInvalid
	}
	if _, code = svc.Handle(ctx, uint32(os.Getuid()), access.Command{
		Op: "company.select", Owner: "tmpl", Session: login.Session,
		Activation: login.Activation, Name: companyID,
	}); code != access.OK {
		st.Close()
		return os.ErrInvalid
	}
	return st.Close()
}

func copyIPCTemplateTree(src, dst string) error {
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.Name() == "database.lock" {
			continue
		}
		srcPath := filepath.Join(src, entry.Name())
		dstPath := filepath.Join(dst, entry.Name())
		if entry.IsDir() {
			if err := os.Mkdir(dstPath, 0700); err != nil {
				return err
			}
			if err := copyIPCTemplateTree(srcPath, dstPath); err != nil {
				return err
			}
			continue
		}
		data, err := os.ReadFile(srcPath)
		if err != nil {
			return err
		}
		if err := os.WriteFile(dstPath, data, 0600); err != nil {
			return err
		}
	}
	return nil
}

func openStateFromTemplate(t *testing.T, src, dst string) *storage.Store {
	t.Helper()
	if err := copyIPCTemplateTree(src, dst); err != nil {
		t.Fatal(err)
	}
	st, err := storage.Open(dst)
	if err != nil {
		t.Fatal(err)
	}
	return st
}

func openPPStateFromTemplate(t *testing.T, dst string) *storage.Store {
	t.Helper()
	initIPCTemplates()
	if ipcTemplates.err != nil {
		t.Fatal(ipcTemplates.err)
	}
	return openStateFromTemplate(t, ipcTemplates.ppStateDir, dst)
}

func openInspectStateFromTemplate(t *testing.T, dst string) *storage.Store {
	t.Helper()
	initIPCTemplates()
	if ipcTemplates.err != nil {
		t.Fatal(ipcTemplates.err)
	}
	return openStateFromTemplate(t, ipcTemplates.inspectStateDir, dst)
}

func mustShortTempDir(t *testing.T, prefix string) string {
	t.Helper()
	root, e := os.MkdirTemp("", prefix)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { os.RemoveAll(root) })
	return root
}

func assertCachedCryptoHash(t *testing.T, local *cachedCrypto, realCrypto security.Crypto, pw string) {
	t.Helper()
	v1, c1 := local.Hash(pw)
	v2, c2 := local.Hash(pw)
	if c1 != access.OK || c2 != access.OK {
		t.Fatal(c1, c2)
	}
	if v1.Algorithm != "argon2id-v19" || v1.Memory != 19456 || v1.Iterations != 2 {
		t.Fatal("unexpected KDF parameters", v1)
	}
	if v1.Parallelism != 1 || len(v1.Salt) != 16 || len(v1.Hash) != 32 {
		t.Fatal("unexpected KDF shape", v1)
	}
	if !bytes.Equal(v1.Salt, v2.Salt) || !bytes.Equal(v1.Hash, v2.Hash) {
		t.Fatal("cached Hash diverged")
	}
	if !realCrypto.Verify(pw, v1) || realCrypto.Verify("wrong", v1) {
		t.Fatal("production Crypto disagreed with cached Hash")
	}
}

func TestCachedCryptoMatchesProduction(t *testing.T) {
	t.Parallel()
	local := &cachedCrypto{
		hashes:   map[string]access.Verifier{},
		verifies: map[cryptoCacheKey][]byte{},
	}
	realCrypto := security.Crypto{}
	pw := "synthetic PPPoE password"
	assertCachedCryptoHash(t, local, realCrypto, pw)
	realV, code := realCrypto.Hash(pw)
	if code != access.OK {
		t.Fatal(code)
	}
	for range 2 {
		if !local.Verify(pw, realV) {
			t.Fatal("cached Verify disagreed with production Hash")
		}
	}
	if local.Verify("wrong", realV) {
		t.Fatal("cached Verify accepted wrong password")
	}
	bad := realV
	bad.Memory = 1024
	if local.Verify(pw, bad) {
		t.Fatal("accepted non-production KDF parameters")
	}
	tok, tc := local.Token()
	if tc != access.OK || len(tok) != 64 || !local.Equal(local.Digest(tok), realCrypto.Digest(tok)) {
		t.Fatal("token/digest mismatch")
	}
}
