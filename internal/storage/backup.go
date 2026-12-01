package storage

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/cockroachdb/errors"
	"ramos/internal/connection"
	"ramos/internal/preference"
)

type BackupInfo struct {
	ID        string `json:"id"`
	CreatedAt string `json:"createdAt"`
	Size      int64  `json:"size"`
	Reason    string `json:"reason"`
}

// ConfigurationState never crosses the WebView bridge. It includes ciphertext,
// not keyring keys or plaintext credentials, for same-computer recovery.
type ConfigurationState struct {
	Connections []connection.Profile
	Preferences preference.Snapshot
	Credentials map[string]CredentialRecord
}

func (s ConfigurationState) Revision() string {
	raw, _ := json.Marshal(s)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func newConfigurationID() (string, error) {
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(id[:]), nil
}

var backupName = regexp.MustCompile(`^config-(manual|import|restore|upgrade)-[0-9]{8}T[0-9]{6}\.[0-9]{9}Z-[a-f0-9]{32}\.db$`)

func backupDatabase(ctx context.Context, db *sql.DB, filename, reason string) (BackupInfo, error) {
	switch reason {
	case "manual", "import", "restore", "upgrade":
	default:
		return BackupInfo{}, errors.New("Invalid backup reason")
	}
	dir := filepath.Join(filepath.Dir(filename), "backups")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return BackupInfo{}, err
	}
	id, err := newConfigurationID()
	if err != nil {
		return BackupInfo{}, err
	}
	name := "config-" + reason + "-" + time.Now().UTC().Format("20060102T150405.000000000Z") + "-" + id + ".db"
	path := filepath.Join(dir, name)
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return BackupInfo{}, err
	}
	if err = file.Close(); err != nil {
		_ = os.Remove(path)
		return BackupInfo{}, err
	}
	ok := false
	defer func() {
		if !ok {
			_ = os.Remove(path)
		}
	}()
	// VACUUM INTO reads a consistent SQLite snapshot, including committed WAL data.
	// Never copy connections.db directly while another connection may be writing.
	if _, err = db.ExecContext(ctx, "VACUUM INTO ?", path); err != nil {
		return BackupInfo{}, errors.Wrap(err, "Cannot create a consistent configuration backup")
	}
	file, err = os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return BackupInfo{}, err
	}
	err = file.Sync()
	closeErr := file.Close()
	if err != nil {
		return BackupInfo{}, err
	}
	if closeErr != nil {
		return BackupInfo{}, closeErr
	}
	info, err := os.Stat(path)
	if err != nil {
		return BackupInfo{}, err
	}
	ok = true
	return BackupInfo{ID: name, CreatedAt: info.ModTime().UTC().Format(time.RFC3339Nano), Size: info.Size(), Reason: reason}, nil
}

func (s *Store) Backup(ctx context.Context, reason string) (BackupInfo, error) {
	return backupDatabase(ctx, s.db, s.filename, reason)
}

func (s *Store) ListBackups() ([]BackupInfo, error) {
	dir := filepath.Join(filepath.Dir(s.filename), "backups")
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return []BackupInfo{}, nil
	}
	if err != nil {
		return nil, err
	}
	result := []BackupInfo{}
	for _, entry := range entries {
		match := backupName.FindStringSubmatch(entry.Name())
		if match == nil || !entry.Type().IsRegular() {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			return nil, err
		}
		result = append(result, BackupInfo{ID: entry.Name(), CreatedAt: info.ModTime().UTC().Format(time.RFC3339Nano), Size: info.Size(), Reason: match[1]})
	}
	sort.Slice(result, func(i, j int) bool { return result[i].CreatedAt > result[j].CreatedAt })
	if len(result) > 100 {
		result = result[:100]
	}
	return result, nil
}

func (s *Store) ReadBackup(ctx context.Context, id string) (ConfigurationState, error) {
	if !backupName.MatchString(id) {
		return ConfigurationState{}, errors.New("Select a valid local backup")
	}
	path := filepath.Join(filepath.Dir(s.filename), "backups", id)
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 128<<20 {
		return ConfigurationState{}, errors.New("The backup cannot be read or exceeds the 128 MiB limit")
	}
	path, err = filepath.Abs(path)
	if err != nil {
		return ConfigurationState{}, err
	}
	path = filepath.ToSlash(path)
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	uri := url.URL{Scheme: "file", Path: path, RawQuery: "mode=ro"}
	db, err := sql.Open("sqlite", uri.String())
	if err != nil {
		return ConfigurationState{}, err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	var check string
	if err = db.QueryRowContext(ctx, "PRAGMA quick_check").Scan(&check); err != nil || check != "ok" {
		return ConfigurationState{}, errors.New("The backup database failed verification")
	}
	return readConfiguration(ctx, db)
}

func (s *Store) Configuration(ctx context.Context) (ConfigurationState, error) {
	return readConfiguration(ctx, s.db)
}

func readConfiguration(ctx context.Context, db *sql.DB) (ConfigurationState, error) {
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return ConfigurationState{}, err
	}
	defer tx.Rollback()
	return readConfigurationTx(ctx, tx)
}

func readConfigurationTx(ctx context.Context, tx *sql.Tx) (ConfigurationState, error) {
	result := ConfigurationState{Connections: []connection.Profile{}, Preferences: preference.Snapshot{Values: preference.Defaults()}, Credentials: map[string]CredentialRecord{}}
	var version int
	if err := tx.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return result, err
	}
	if version < 1 || version > 4 {
		return result, errors.New("The backup database version is not supported")
	}
	display := "0,0"
	if version >= 3 {
		display = "desktop_width,desktop_height"
	}
	options := "'{}'"
	if version >= 4 {
		options = "options_json"
	}
	rows, err := tx.QueryContext(ctx, `SELECT id,name,protocol,host,port,username,domain,group_name,updated_at,`+display+`,`+options+` FROM connections ORDER BY id`)
	if err != nil {
		return result, err
	}
	for rows.Next() {
		var p connection.Profile
		var raw string
		if err = rows.Scan(&p.ID, &p.Name, &p.Protocol, &p.Host, &p.Port, &p.Username, &p.Domain, &p.Group, &p.UpdatedAt, &p.DesktopWidth, &p.DesktopHeight, &raw); err != nil {
			break
		}
		if err = decodeOptions(&p.Input, raw); err != nil {
			break
		}
		result.Connections = append(result.Connections, p)
		if len(result.Connections) > MaxConfigurationConnections {
			err = errors.New("The configuration exceeds the 5000-session limit")
			break
		}
	}
	if err == nil {
		err = rows.Err()
	}
	_ = rows.Close()
	if err != nil {
		return result, err
	}
	if version >= 2 {
		rows, err = tx.QueryContext(ctx, `SELECT profile_id,target,method,key_id,sealed FROM credentials ORDER BY profile_id`)
		if err != nil {
			return result, err
		}
		for rows.Next() {
			var id string
			var c CredentialRecord
			if err = rows.Scan(&id, &c.Target, &c.Method, &c.KeyID, &c.Sealed); err != nil {
				break
			}
			result.Credentials[id] = c
		}
		if err == nil {
			err = rows.Err()
		}
		_ = rows.Close()
		if err != nil {
			return result, err
		}
	}
	var exists int
	if err = tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='app_preferences'").Scan(&exists); err != nil {
		return result, err
	}
	if exists != 0 {
		var raw string
		err = tx.QueryRowContext(ctx, "SELECT revision,payload FROM app_preferences WHERE id=1").Scan(&result.Preferences.Revision, &raw)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return result, err
		}
		if err == nil {
			if len(raw) > 8192 || result.Preferences.Revision < 1 || json.Unmarshal([]byte(raw), &result.Preferences.Values) != nil {
				return result, errors.New("The application settings in the backup are invalid")
			}
			if err = result.Preferences.Values.Validate(); err != nil {
				return result, err
			}
		}
	}
	return result, nil
}

// ApplyConfiguration checks the reviewed revision inside the same transaction
// as all writes. An outside writer invalidates the preview, never silently wins.
func (s *Store) ApplyConfiguration(ctx context.Context, expected string, next ConfigurationState) error {
	if err := validateState(next); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	current, err := readConfigurationTx(ctx, tx)
	if err != nil {
		return err
	}
	if current.Revision() != expected {
		return errors.New("The configuration has changed; reload the import or restore preview")
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM connections; DELETE FROM credentials;"); err != nil {
		return err
	}
	for _, p := range next.Connections {
		raw, err := json.Marshal(p.Options())
		if err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO connections VALUES (?,?,?,?,?,?,?,?,?,?,?,?)`, p.ID, p.Name, p.Protocol, p.Host, p.Port, p.Username, p.Domain, p.Group, p.UpdatedAt, p.DesktopWidth, p.DesktopHeight, string(raw)); err != nil {
			return err
		}
	}
	for id, c := range next.Credentials {
		if _, err = tx.ExecContext(ctx, `INSERT INTO credentials VALUES (?,?,?,?,?)`, id, c.Target, c.Method, c.KeyID, c.Sealed); err != nil {
			return err
		}
	}
	raw, err := json.Marshal(next.Preferences.Values)
	if err != nil {
		return err
	}
	if current.Preferences.Revision >= 1<<52 {
		return errors.New("The settings version exceeds the limit")
	}
	// Always advance revision, including restores of an older snapshot.
	if _, err = tx.ExecContext(ctx, `INSERT INTO app_preferences(id,revision,payload) VALUES(1,?,?) ON CONFLICT(id) DO UPDATE SET revision=excluded.revision,payload=excluded.payload`, current.Preferences.Revision+1, string(raw)); err != nil {
		return err
	}
	return tx.Commit()
}

func validateState(s ConfigurationState) error {
	if err := s.Preferences.Values.Validate(); err != nil {
		return err
	}
	inputs := make([]connection.Input, len(s.Connections))
	ids := map[string]bool{}
	for i, p := range s.Connections {
		inputs[i] = p.Input
		ids[p.ID] = true
	}
	if _, err := validateConnections(inputs); err != nil {
		return err
	}
	for id, c := range s.Credentials {
		if !ids[id] || len(c.Sealed) > 2<<20 || len(c.Target) > 2048 || len(c.KeyID) > 128 || (c.Method != "password" && c.Method != "key") {
			return fmt.Errorf("Invalid credential record in the backup")
		}
	}
	return nil
}
