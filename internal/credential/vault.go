// Package credential keeps plaintext out of profiles and persistent configuration.
package credential

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"github.com/cockroachdb/errors"
	"net"
	"strings"
	"sync"

	"github.com/zalando/go-keyring"
	"golang.org/x/crypto/ssh"
	"ramos/internal/apperror"
	"ramos/internal/connection"
	"ramos/internal/storage"
)

// Pre-rename identifier: changing it would orphan existing OS keyring entries.
const service = "Xterm Deck / credential keys v1"

type Secret struct {
	Method     string `json:"method"`
	Password   string `json:"password"`
	PrivateKey string `json:"privateKey"`
	Passphrase string `json:"passphrase"`
}
type Update struct {
	Action string `json:"action"` // keep, replace, remove
	Scope  string `json:"scope"`  // session, system
	Secret Secret `json:"secret"`
}
type Status struct {
	Available bool   `json:"available"`
	Method    string `json:"method"`
	Scope     string `json:"scope"`
}
type SaveResult struct {
	Profile    connection.Profile `json:"profile"`
	Credential Status             `json:"credential"`
	Warning    string             `json:"warning"`
}
type Keyring interface {
	Set(string, string, string) error
	Get(string, string) (string, error)
	Delete(string, string) error
}
type SystemKeyring struct{}

func (SystemKeyring) Set(s, k, v string) error        { return keyring.Set(s, k, v) }
func (SystemKeyring) Get(s, k string) (string, error) { return keyring.Get(s, k) }
func (SystemKeyring) Delete(s, k string) error        { return keyring.Delete(s, k) }

type entry struct {
	target string
	secret Secret
}
type Vault struct {
	mu     sync.Mutex
	db     *storage.Store
	keys   Keyring
	memory map[string]entry
}

func New(db *storage.Store, keys Keyring) *Vault {
	return &Vault{db: db, keys: keys, memory: make(map[string]entry)}
}
func (v *Vault) Close() { v.mu.Lock(); defer v.mu.Unlock(); clear(v.memory) }

// Forget discards session-only secrets after importing changed profiles. Old
// system keys are kept so a pre-import database snapshot can still be recovered.
func (v *Vault) Forget(ids []string) {
	v.mu.Lock()
	defer v.mu.Unlock()
	for _, id := range ids {
		delete(v.memory, id)
	}
}

func (v *Vault) Delete(ctx context.Context, id string) (string, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	key, err := v.db.Delete(ctx, id)
	if err != nil {
		return "", err
	}
	delete(v.memory, id)
	if key != "" {
		if err = v.keys.Delete(service, key); err != nil && !errors.Is(err, keyring.ErrNotFound) {
			return "The session was deleted, but the old key could not be removed from the system credential store.", nil
		}
	}
	return "", nil
}

// SSH and its SFTP subsystem may share credentials, but different destinations may not.
func target(p connection.Input) string {
	protocol := string(p.Protocol)
	if p.Protocol == connection.SFTP {
		protocol = string(connection.SSH)
	}
	host := strings.ToLower(strings.TrimSuffix(p.Host, "."))
	if ip := net.ParseIP(host); ip != nil {
		host = ip.String()
	}
	parts := []any{p.ID, protocol, host, p.Port, p.Username, p.Domain}
	if p.JumpProfileID != "" {
		parts = append(parts, p.JumpProfileID)
	}
	if p.Protocol == connection.FTPS {
		parts = append(parts, p.FTPSMode)
	}
	value, _ := json.Marshal(parts)
	return string(value)
}
func validate(p connection.Input, s Secret) (Secret, error) {
	if p.Protocol == connection.Telnet {
		return Secret{}, errors.New("Log in to Telnet from the terminal")
	}
	if p.Protocol == connection.Serial {
		return Secret{}, errors.New("Serial connections do not use login credentials")
	}
	if len(s.Password) > 64*1024 || len(s.Passphrase) > 64*1024 || len(s.PrivateKey) > 1024*1024 {
		return Secret{}, errors.New("The credential content is too long")
	}
	switch s.Method {
	case "password":
		if s.Password == "" {
			return Secret{}, errors.New("Enter a password, or choose to enter it when connecting")
		}
		s.PrivateKey = ""
		s.Passphrase = ""
	case "key":
		if p.Protocol != connection.SSH && p.Protocol != connection.SFTP {
			return Secret{}, errors.New("This protocol does not support private key authentication")
		}
		var err error
		if s.Passphrase != "" {
			_, err = ssh.ParsePrivateKeyWithPassphrase([]byte(s.PrivateKey), []byte(s.Passphrase))
		} else {
			_, err = ssh.ParsePrivateKey([]byte(s.PrivateKey))
		}
		if err != nil {
			return Secret{}, apperror.Wrap("key_invalid", err)
		}
		s.Password = ""
	default:
		return Secret{}, errors.New("Unsupported authentication method")
	}
	return s, nil
}
func aad(r *storage.CredentialRecord) []byte {
	// Pre-rename AAD prefix: changing it would make existing ciphertext undecryptable.
	b, _ := json.Marshal([]string{"xterm-deck-credential-v1", r.Target, r.Method, r.KeyID})
	return b
}
func seal(r *storage.CredentialRecord, s Secret, key []byte) error {
	block, err := aes.NewCipher(key)
	if err != nil {
		return err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return err
	}
	plain, err := json.Marshal(s)
	if err != nil {
		return err
	}
	defer clear(plain)
	nonce := make([]byte, gcm.NonceSize())
	if _, err = rand.Read(nonce); err != nil {
		return err
	}
	r.Sealed = gcm.Seal(nonce, nonce, plain, aad(r))
	return nil
}
func (v *Vault) Save(ctx context.Context, input connection.Input, u Update) (SaveResult, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	var result SaveResult
	p, err := connection.Normalize(input)
	if err != nil {
		return result, err
	}
	if u.Action == "" {
		u.Action = "keep"
	}
	if u.Action != "keep" && u.Action != "replace" && u.Action != "remove" {
		return result, errors.New("Invalid credential action")
	}
	if u.Action == "replace" {
		u.Secret, err = validate(p, u.Secret)
		if err != nil {
			return result, err
		}
		if u.Scope != "session" && u.Scope != "system" {
			return result, errors.New("Choose how to store the credential")
		}
	}
	var key []byte
	var keyID string
	if u.Action == "replace" && u.Scope == "system" {
		key = make([]byte, 32)
		defer clear(key)
		if _, err = rand.Read(key); err != nil {
			return result, err
		}
		id := make([]byte, 16)
		if _, err = rand.Read(id); err != nil {
			return result, err
		}
		keyID = hex.EncodeToString(id)
		if err = v.keys.Set(service, keyID, base64.StdEncoding.EncodeToString(key)); err != nil {
			return result, apperror.New("credential_unavailable", "The system credential store cannot save; unlock it or disable secure storage and retry. The connection has not been saved")
		}
	}
	var oldKey string
	var kept *storage.CredentialRecord
	profile, err := v.db.SaveWithCredential(ctx, p, func(saved connection.Profile, old *storage.CredentialRecord) (*storage.CredentialRecord, error) {
		if old != nil {
			oldKey = old.KeyID
		}
		if u.Action == "keep" && old != nil && old.Target == target(saved.Input) && saved.Protocol != connection.Telnet && saved.Protocol != connection.Serial {
			kept = old
			return old, nil
		}
		if u.Action == "replace" && u.Scope == "system" {
			kept = &storage.CredentialRecord{Target: target(saved.Input), Method: u.Secret.Method, KeyID: keyID}
			return kept, seal(kept, u.Secret, key)
		}
		return nil, nil
	})
	if err != nil {
		if keyID != "" {
			_ = v.keys.Delete(service, keyID)
		}
		return result, err
	}
	existing, hasMemory := v.memory[profile.ID]
	if u.Action != "keep" || existing.target != target(profile.Input) || profile.Protocol == connection.Telnet || profile.Protocol == connection.Serial {
		delete(v.memory, profile.ID)
		hasMemory = false
	}
	if u.Action == "replace" && u.Scope == "session" {
		v.memory[profile.ID] = entry{target(profile.Input), u.Secret}
		existing = v.memory[profile.ID]
		hasMemory = true
	}
	result.Profile = profile
	if hasMemory {
		result.Credential = Status{true, existing.secret.Method, "session"}
	} else if kept != nil {
		result.Credential = Status{true, kept.Method, "system"}
	}
	if oldKey != "" && (kept == nil || oldKey != kept.KeyID) {
		if err = v.keys.Delete(service, oldKey); err != nil && !errors.Is(err, keyring.ErrNotFound) {
			result.Warning = "The connection was saved, but the old encryption key could not be removed from the system credential store; the old credential is no longer used."
		}
	}
	return result, nil
}

func (v *Vault) lookup(ctx context.Context, input connection.Input) (connection.Input, *storage.CredentialRecord, error) {
	p, err := connection.Normalize(input)
	if err != nil {
		return p, nil, err
	}
	saved, record, err := v.db.GetWithCredential(ctx, p.ID)
	if err != nil {
		return p, nil, err
	}
	if target(saved.Input) != target(p) {
		return p, nil, errors.New("The host, port or account has changed; configure the credential again")
	}
	if record != nil && record.Target != target(p) {
		record = nil
	}
	return p, record, nil
}
func (v *Vault) Status(ctx context.Context, p connection.Input) (Status, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if p.ID == "" {
		return Status{}, nil
	}
	p, r, err := v.lookup(ctx, p)
	if err != nil {
		return Status{}, err
	}
	if e, ok := v.memory[p.ID]; ok && e.target == target(p) {
		return Status{true, e.secret.Method, "session"}, nil
	}
	if r != nil {
		return Status{true, r.Method, "system"}, nil
	}
	return Status{}, nil
}
func (v *Vault) Resolve(ctx context.Context, p connection.Input) (Secret, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	p, r, err := v.lookup(ctx, p)
	if err != nil {
		return Secret{}, err
	}
	if e, ok := v.memory[p.ID]; ok && e.target == target(p) {
		return e.secret, nil
	}
	if r == nil {
		return Secret{}, errors.New("No configured credential is available; enter it for this session or edit the connection")
	}
	encoded, err := v.keys.Get(service, r.KeyID)
	if err != nil {
		return Secret{}, apperror.New("credential_unavailable", "Cannot read the system credential store; unlock it and retry, or enter credentials for this session")
	}
	key, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(key) != 32 {
		return Secret{}, errors.New("The credential key is invalid; configure it again")
	}
	defer clear(key)
	block, err := aes.NewCipher(key)
	if err != nil {
		return Secret{}, errors.New("The credential key is invalid")
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return Secret{}, err
	}
	if len(r.Sealed) < gcm.NonceSize() {
		return Secret{}, errors.New("The credential ciphertext is corrupted; configure it again")
	}
	plain, err := gcm.Open(nil, r.Sealed[:gcm.NonceSize()], r.Sealed[gcm.NonceSize():], aad(r))
	if err != nil {
		return Secret{}, errors.New("Credential verification failed; configure it again")
	}
	defer clear(plain)
	var secret Secret
	if json.Unmarshal(plain, &secret) != nil || secret.Method != r.Method {
		return Secret{}, errors.New("The credential content is invalid; configure it again")
	}
	return validate(p, secret)
}
