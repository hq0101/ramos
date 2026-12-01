package credential

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/zalando/go-keyring"
	"ramos/internal/connection"
	"ramos/internal/storage"
)

type fakeKeys struct {
	values map[string]string
	fail   bool
}

func (f *fakeKeys) Set(s, k, v string) error {
	if f.fail {
		return errors.New("test unavailable")
	}
	f.values[s+k] = v
	return nil
}
func (f *fakeKeys) Get(s, k string) (string, error) {
	if f.fail {
		return "", errors.New("test locked")
	}
	v, ok := f.values[s+k]
	if !ok {
		return "", keyring.ErrNotFound
	}
	return v, nil
}
func (f *fakeKeys) Delete(s, k string) error {
	if f.fail {
		return errors.New("test locked")
	}
	delete(f.values, s+k)
	return nil
}
func fixture(t *testing.T) (*Vault, *storage.Store, *fakeKeys, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "connections.db")
	db, err := storage.Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	keys := &fakeKeys{values: map[string]string{}}
	v := New(db, keys)
	t.Cleanup(v.Close)
	return v, db, keys, path
}
func profile() connection.Input {
	return connection.Input{Name: "fixture", Protocol: connection.SSH, Host: "example.test", Port: 22, Username: "fixture", Group: "test"}
}
func password(scope, value string) Update {
	return Update{Action: "replace", Scope: scope, Secret: Secret{Method: "password", Password: value}}
}
func save(t *testing.T, v *Vault, p connection.Input, u Update) SaveResult {
	t.Helper()
	r, e := v.Save(context.Background(), p, u)
	if e != nil {
		t.Fatal(e)
	}
	return r
}
func resolve(t *testing.T, v *Vault, p connection.Input) Secret {
	t.Helper()
	s, e := v.Resolve(context.Background(), p)
	if e != nil {
		t.Fatal(e)
	}
	return s
}

func TestSessionCredentialsStayOutOfPersistence(t *testing.T) {
	v, db, keys, path := fixture(t)
	r := save(t, v, profile(), password("session", "session-fixture-unique"))
	if r.Credential.Scope != "session" || resolve(t, v, r.Profile.Input).Password != "session-fixture-unique" {
		t.Fatal("session credential missing")
	}
	if len(keys.values) != 0 {
		t.Fatal("session secret touched keyring")
	}
	_, record, err := db.GetWithCredential(context.Background(), r.Profile.ID)
	if err != nil || record != nil {
		t.Fatal("session credential persisted")
	}
	profiles, _ := db.List(context.Background())
	encoded, _ := json.Marshal(profiles)
	data, _ := os.ReadFile(path)
	if bytes.Contains(encoded, []byte("session-fixture-unique")) || bytes.Contains(data, []byte("session-fixture-unique")) {
		t.Fatal("plaintext persisted")
	}
	v.Close()
	fresh := New(db, keys)
	defer fresh.Close()
	status, err := fresh.Status(context.Background(), r.Profile.Input)
	if err != nil || status.Available {
		t.Fatal("session credential survived restart")
	}
}
func TestPersistentRoundTripAndLifecycle(t *testing.T) {
	v, db, keys, path := fixture(t)
	r := save(t, v, profile(), password("system", "persist-fixture-unique"))
	if r.Credential.Scope != "system" || len(keys.values) != 1 {
		t.Fatal("credential not persisted")
	}
	data, _ := os.ReadFile(path)
	if bytes.Contains(data, []byte("persist-fixture-unique")) {
		t.Fatal("database contains password")
	}
	for _, value := range keys.values {
		if value == "persist-fixture-unique" || len(value) > 128 {
			t.Fatal("keyring must only hold encryption key")
		}
	}
	v.Close()
	_ = db.Close()
	db2, err := storage.Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer db2.Close()
	fresh := New(db2, keys)
	defer fresh.Close()
	if resolve(t, fresh, r.Profile.Input).Password != "persist-fixture-unique" {
		t.Fatal("restart lost credential")
	}
	p := r.Profile.Input
	p.Name = "renamed"
	p.Group = "another"
	r = save(t, fresh, p, Update{Action: "keep"})
	if resolve(t, fresh, r.Profile.Input).Password != "persist-fixture-unique" {
		t.Fatal("rename changed credential")
	}
	r = save(t, fresh, r.Profile.Input, password("system", "replacement"))
	if len(keys.values) != 1 || resolve(t, fresh, r.Profile.Input).Password != "replacement" {
		t.Fatal("replacement did not retire key")
	}
	r = save(t, fresh, r.Profile.Input, password("session", "temporary"))
	if len(keys.values) != 0 || resolve(t, fresh, r.Profile.Input).Password != "temporary" {
		t.Fatal("session replacement left old persistent secret")
	}
	save(t, fresh, r.Profile.Input, Update{Action: "remove"})
	if _, err = fresh.Resolve(context.Background(), r.Profile.Input); err == nil {
		t.Fatal("removed credential resolved")
	}
}
func TestBoundTargetsAndSSHSubsystem(t *testing.T) {
	for _, scope := range []string{"session", "system"} {
		t.Run(scope, func(t *testing.T) {
			v, _, keys, _ := fixture(t)
			r := save(t, v, profile(), password(scope, "bound-fixture"))
			p := r.Profile.Input
			p.Protocol = connection.SFTP
			if resolve(t, v, p).Password != "bound-fixture" {
				t.Fatal("SSH to SFTP reuse failed")
			}
			p.Host = "EXAMPLE.TEST."
			if resolve(t, v, p).Password != "bound-fixture" {
				t.Fatal("host normalization failed")
			}
			for _, change := range []func(*connection.Input){func(p *connection.Input) { p.Host = "other.test" }, func(p *connection.Input) { p.Port = 2222 }, func(p *connection.Input) { p.Username = "other" }, func(p *connection.Input) { p.Protocol = connection.RDP }, func(p *connection.Input) { p.ID = "other" }} {
				p = r.Profile.Input
				change(&p)
				if _, err := v.Resolve(context.Background(), p); err == nil {
					t.Fatal("credential escaped target binding")
				}
			}
			p = r.Profile.Input
			p.Host = "other.test"
			changed := save(t, v, p, Update{Action: "keep"})
			if changed.Credential.Available || len(keys.values) != 0 {
				t.Fatal("target change kept credentials")
			}
		})
	}
}
func TestKeyringFailureAndFailedSavePreserveOriginal(t *testing.T) {
	v, _, keys, _ := fixture(t)
	r := save(t, v, profile(), password("system", "original-fixture"))
	p := r.Profile.Input
	p.Name = "unsaved"
	keys.fail = true
	if _, err := v.Save(context.Background(), p, password("system", "replacement-fixture")); err == nil {
		t.Fatal("keyring failure ignored")
	}
	keys.fail = false
	if resolve(t, v, r.Profile.Input).Password != "original-fixture" {
		t.Fatal("original credential lost")
	}
	p.ID = "missing"
	if _, err := v.Save(context.Background(), p, password("system", "orphan-fixture")); err == nil {
		t.Fatal("missing profile accepted")
	}
	if len(keys.values) != 1 {
		t.Fatal("failed transaction orphaned key")
	}
	keys.fail = true
	if _, err := v.Resolve(context.Background(), r.Profile.Input); err == nil {
		t.Fatal("locked keyring silently bypassed")
	}
}
func TestCipherIntegrityAndTransplant(t *testing.T) {
	for _, kind := range []string{"cipher", "metadata", "transplant"} {
		t.Run(kind, func(t *testing.T) {
			v, db, _, _ := fixture(t)
			r := save(t, v, profile(), password("system", "integrity-fixture"))
			p := r.Profile.Input
			_, record, _ := db.GetWithCredential(context.Background(), p.ID)
			switch kind {
			case "cipher":
				record.Sealed[len(record.Sealed)-1] ^= 1
			case "metadata":
				record.Method = "key"
			case "transplant":
				p.ID = ""
				p.Name = "other"
			}
			changed, err := db.SaveWithCredential(context.Background(), p, func(saved connection.Profile, _ *storage.CredentialRecord) (*storage.CredentialRecord, error) {
				record.Target = target(saved.Input)
				return record, nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if _, err = v.Resolve(context.Background(), changed.Input); err == nil {
				t.Fatal("tampered credential accepted")
			}
		})
	}
}
func TestLargePrivateKeyAndValidation(t *testing.T) {
	v, db, keys, path := fixture(t)
	rsaKey, err := rsa.GenerateKey(rand.Reader, 4096)
	if err != nil {
		t.Fatal(err)
	}
	private := string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(rsaKey)}))
	if len(private) < 2560 {
		t.Fatal("fixture too short")
	}
	u := Update{Action: "replace", Scope: "system", Secret: Secret{Method: "key", PrivateKey: private, Password: "discard-fixture"}}
	r := save(t, v, profile(), u)
	fresh := New(db, keys)
	defer fresh.Close()
	secret := resolve(t, fresh, r.Profile.Input)
	if secret.PrivateKey != private || secret.Password != "" {
		t.Fatal("private key roundtrip failed")
	}
	data, _ := os.ReadFile(path)
	if bytes.Contains(data, []byte("BEGIN RSA PRIVATE KEY")) {
		t.Fatal("private key stored in plaintext")
	}
	for _, proto := range []connection.Protocol{connection.RDP, connection.VNC, connection.Telnet} {
		p := profile()
		p.Protocol = proto
		if _, err = v.Save(context.Background(), p, u); err == nil {
			t.Fatal("unsupported key accepted")
		}
	}
	u.Secret.PrivateKey = "invalid-private-key"
	if _, err = v.Save(context.Background(), profile(), u); err == nil {
		t.Fatal("invalid key accepted")
	}
}
func TestConcurrentCredentialOperations(t *testing.T) {
	v, _, _, _ := fixture(t)
	r := save(t, v, profile(), password("session", "parallel-fixture"))
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 10; j++ {
				_, err := v.Status(context.Background(), r.Profile.Input)
				if err != nil {
					t.Error(err)
				}
				_, err = v.Resolve(context.Background(), r.Profile.Input)
				if err != nil {
					t.Error(err)
				}
			}
		}()
	}
	wg.Wait()
}
func TestNativeKeyringRoundTrip(t *testing.T) {
	if os.Getenv("RAMOS_KEYRING_TEST") != "1" {
		t.Skip("explicit native keyring test only")
	}
	v, db, _, path := fixture(t)
	v.keys = SystemKeyring{}
	r := save(t, v, profile(), password("system", "test-only-not-a-real-password"))
	defer func() {
		if _, err := v.Save(context.Background(), r.Profile.Input, Update{Action: "remove"}); err != nil {
			t.Error("test key cleanup failed")
		}
	}()
	v.Close()
	fresh := New(db, SystemKeyring{})
	defer fresh.Close()
	if resolve(t, fresh, r.Profile.Input).Password != "test-only-not-a-real-password" {
		t.Fatal("native keyring roundtrip failed")
	}
	data, _ := os.ReadFile(path)
	if bytes.Contains(data, []byte("test-only-not-a-real-password")) {
		t.Fatal("plaintext persisted")
	}
}
