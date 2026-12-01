package remote

import (
	"encoding/json"
	"github.com/cockroachdb/errors"
	"os"
	"path/filepath"
	"sync"
	"ramos/internal/apperror"
	"ramos/internal/connection"
)

// Trust stores public server identities, never user credentials.
type Trust struct {
	mu      sync.Mutex
	path    string
	entries map[string]string
}

func (s *Service) TrustedSSH(p connection.Input) string {
	s.trust.mu.Lock()
	defer s.trust.mu.Unlock()
	return s.trust.entries["ssh:"+Address(p)]
}

func NewTrust(path string) (*Trust, error) {
	t := &Trust{path: path, entries: map[string]string{}}
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return t, nil
	}
	if err != nil {
		return nil, err
	}
	if err = json.Unmarshal(b, &t.entries); err != nil {
		return nil, errors.New("The server trust records are corrupted; check the configuration file")
	}
	if t.entries == nil {
		t.entries = map[string]string{}
	}
	return t, nil
}
func (t *Trust) Annotate(kind string, i Identity) Identity {
	t.mu.Lock()
	defer t.mu.Unlock()
	previous := t.entries[kind+":"+i.Address]
	i.Known = previous != "" && previous == i.Fingerprint
	i.Changed = previous != "" && !i.Known
	i.Previous = previous
	return i
}

// Remember only adds a first identity or reaffirms an identical one. A changed
// identity is never silently overwritten by a connection retry.
func (t *Trust) Remember(kind string, i Identity) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	key := kind + ":" + i.Address
	if old := t.entries[key]; old != "" && old != i.Fingerprint {
		return apperror.New("identity_rejected", "The host identity has changed; the trusted record cannot be overwritten automatically")
	}
	if i.Fingerprint == "" {
		return errors.New("The host fingerprint is empty")
	}
	return t.store(key, i.Fingerprint)
}

// Replace overwrites a changed identity after an explicit user decision and
// returns the previous fingerprint for audit display.
func (t *Trust) Replace(kind string, i Identity) (string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if i.Fingerprint == "" {
		return "", errors.New("The host fingerprint is empty")
	}
	key := kind + ":" + i.Address
	previous := t.entries[key]
	if err := t.store(key, i.Fingerprint); err != nil {
		return "", err
	}
	return previous, nil
}

// Caller holds t.mu.
func (t *Trust) store(key, fingerprint string) error {
	next := make(map[string]string, len(t.entries)+1)
	for k, v := range t.entries {
		next[k] = v
	}
	next[key] = fingerprint
	b, err := json.MarshalIndent(next, "", "  ")
	if err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(t.path), 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(t.path), ".trust-*")
	if err != nil {
		return err
	}
	temp := f.Name()
	defer os.Remove(temp)
	if err = f.Chmod(0600); err == nil {
		_, err = f.Write(b)
	}
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err = os.Rename(temp, t.path); err != nil {
		return err
	}
	t.entries = next
	return nil
}
