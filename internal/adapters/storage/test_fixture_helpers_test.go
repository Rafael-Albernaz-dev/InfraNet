package storage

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
	"infradesktop/internal/modules/access"
	"infradesktop/internal/modules/equipment"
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

type storageTemplateState struct {
	once       sync.Once
	root       string
	baseDir    string
	companyDir string
	recovery   string
	err        error
}

var storageTemplates storageTemplateState

func TestMain(m *testing.M) {
	code := m.Run()
	if storageTemplates.root != "" {
		os.RemoveAll(storageTemplates.root)
	}
	os.Exit(code)
}

func initStorageTemplates() {
	storageTemplates.once.Do(func() {
		root, err := os.MkdirTemp("", "id-storage-tmpl-")
		if err != nil {
			storageTemplates.err = err
			return
		}
		if err = os.Chmod(root, 0700); err != nil {
			storageTemplates.err = err
			return
		}
		storageTemplates.root = root
		base := filepath.Join(root, "base")
		company := filepath.Join(root, "company")
		if err = buildBaseTemplate(base); err != nil {
			storageTemplates.err = err
			return
		}
		if err = buildCompanyTemplate(base, company); err != nil {
			storageTemplates.err = err
			return
		}
		storageTemplates.baseDir = base
		storageTemplates.companyDir = company
	})
}

func buildBaseTemplate(dir string) error {
	if err := os.Mkdir(dir, 0700); err != nil {
		return err
	}
	st, err := Open(dir)
	if err != nil {
		return err
	}
	svc := access.New(st, testCrypto, time.Now, 1000, "start", st)
	v, code := svc.Handle(context.Background(), 1000, access.Command{
		Op: "access.register", Name: "technical", Password: password,
	})
	ce := st.Close()
	if code != access.OK {
		return os.ErrInvalid
	}
	if ce != nil {
		return ce
	}
	storageTemplates.recovery = v.Recovery
	return nil
}

func buildCompanyTemplate(base, dir string) error {
	if err := os.Mkdir(dir, 0700); err != nil {
		return err
	}
	if err := copyTemplateTree(base, dir); err != nil {
		return err
	}
	st, err := Open(dir)
	if err != nil {
		return err
	}
	svc := access.New(st, testCrypto, time.Now, 1000, "start", st)
	ctx := context.Background()
	v, code := svc.Handle(ctx, 1000, access.Command{
		Op: "access.login", Owner: "owner", Name: "technical", Password: password,
	})
	if code != access.OK {
		st.Close()
		return os.ErrInvalid
	}
	if _, code = svc.Handle(ctx, 1000, access.Command{
		Op: "company.create", Owner: "owner", Session: v.Session,
		Activation: v.Activation, Operation: companyX, Name: "X",
	}); code != access.OK {
		st.Close()
		return os.ErrInvalid
	}
	if _, code = svc.Handle(ctx, 1000, access.Command{
		Op: "company.select", Owner: "owner", Session: v.Session,
		Activation: v.Activation, Name: companyX,
	}); code != access.OK {
		st.Close()
		return os.ErrInvalid
	}
	return st.Close()
}

func copyTemplateTree(src, dst string) error {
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
			if err := copyTemplateTree(srcPath, dstPath); err != nil {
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

func newJourneyFromTemplate(t *testing.T, withCompany bool) *journey {
	t.Helper()
	initStorageTemplates()
	if storageTemplates.err != nil {
		t.Fatal(storageTemplates.err)
	}
	src := storageTemplates.baseDir
	if withCompany {
		src = storageTemplates.companyDir
	}
	dir := privateDir(t)
	if err := copyTemplateTree(src, dir); err != nil {
		t.Fatal(err)
	}
	st, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	j := &journey{t: t, st: st, now: time.Now(), recovery: storageTemplates.recovery}
	j.svc = access.New(st, testCrypto, func() time.Time { return j.now }, 1000, "start", st)
	t.Cleanup(func() { j.st.Close() })
	v := j.call(access.Command{
		Op: "access.login", Owner: "owner", Name: "technical", Password: password, Remember: true,
	}, access.OK)
	j.q = access.Command{Owner: "owner", Session: v.Session, Activation: v.Activation, Profile: v.Profile}
	return j
}

func newJourneyWithCompany(t *testing.T) *journey {
	t.Helper()
	return newJourneyFromTemplate(t, true)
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
	pw := "isolated test password ç"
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

func assertPPReferencesReopenAndTenRefreshes(
	t *testing.T, j *journey, target equipment.PPTarget, b *equipment.PPObservation, freshID string,
) {
	t.Helper()
	ctx := context.Background()
	refs, c := j.st.PPReferences(ctx, companyX, equipment.PPInput{DeviceID: target.Device.ID})
	if c != equipment.OK || len(refs.References) != 1 || refs.References[0].ID != freshID {
		t.Fatal(refs, c)
	}
	// Reopen actual company DB through selection; old connection is closed.
	j.create(companyY, "Y", access.OK)
	j.selectCompany(companyY, access.OK)
	j.selectCompany(companyX, access.OK)
	cur, c := j.st.PPCurrent(ctx, companyX, target.Device.ID)
	if c != equipment.OK || cur.Current.ID != b.ID {
		t.Fatal(cur, c)
	}
	// At most current + explicit references, even after ten refreshes.
	for i := 0; i < 10; i++ {
		ppSynthetic(t, j, target, 1)
	}
	var n int
	if j.st.unit.QueryRow("SELECT count(*) FROM pppoe_observations").Scan(&n) != nil || n != 2 {
		t.Fatal("hidden history", n)
	}
}

func assertPPReopenAndDeleteCanonical(
	t *testing.T, j *journey, target equipment.PPTarget, in equipment.PPInput, want equipment.PPReference,
) {
	t.Helper()
	ctx := context.Background()
	j.create(companyY, "Y", access.OK)
	j.selectCompany(companyY, access.OK)
	j.selectCompany(companyX, access.OK)
	listed, c := j.st.PPReferences(ctx, companyX, equipment.PPInput{DeviceID: target.Device.ID})
	if c != equipment.OK || len(listed.References) != 1 || listed.References[0] != want {
		t.Fatal("reopen list differs", listed, c)
	}
	deleted := equipment.PPInput{DeviceID: target.Device.ID, ReferenceID: want.ID, Operation: uuid.NewString()}
	if _, c = j.st.DeletePPReference(ctx, companyX, deleted, "ppref:canonical-delete"); c != equipment.OK {
		t.Fatal(c)
	}
	removed, c := j.st.SavePPReference(ctx, companyX, in, "ppref:canonical-second")
	if c != equipment.OK || removed.Effect != "removed" || removed.Reference != nil {
		t.Fatal("deleted receipt recreated reference", removed, c)
	}
}
