package storage

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"github.com/cockroachdb/errors"

	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
	"ramos/internal/connection"
)

type Store struct {
	db       *sql.DB
	filename string
}

func Open(ctx context.Context, filename string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(filename), 0700); err != nil {
		return nil, err
	}
	// Create with private permissions before SQLite opens the file on Unix hosts.
	f, err := os.OpenFile(filename, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err = f.Close(); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", filename)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	fail := func(err error) (*Store, error) { _ = db.Close(); return nil, err }
	if _, err = db.ExecContext(ctx, "PRAGMA busy_timeout=5000"); err != nil {
		return fail(err)
	}
	var version int
	if err = db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return fail(err)
	}
	if version > 4 {
		return fail(errors.New("The configuration store version is newer than this app supports"))
	}
	if version > 0 && version < 4 {
		if _, err = backupDatabase(ctx, db, filename, "upgrade"); err != nil {
			return fail(errors.Wrap(err, "The pre-upgrade backup failed; the configuration store has not been upgraded"))
		}
	}
	if version == 0 {
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return fail(err)
		}
		_, err = tx.ExecContext(ctx, `CREATE TABLE connections (
			id TEXT PRIMARY KEY, name TEXT NOT NULL, protocol TEXT NOT NULL,
			host TEXT NOT NULL, port INTEGER NOT NULL CHECK(port BETWEEN 1 AND 65535),
			username TEXT NOT NULL, domain TEXT NOT NULL, group_name TEXT NOT NULL,
			updated_at TEXT NOT NULL
		); PRAGMA user_version=1;`)
		if err != nil {
			_ = tx.Rollback()
			return fail(err)
		}
		if err = tx.Commit(); err != nil {
			return fail(err)
		}
	}
	if version < 2 {
		if _, err = db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS credentials (
			profile_id TEXT PRIMARY KEY, target TEXT NOT NULL, method TEXT NOT NULL,
			key_id TEXT NOT NULL, sealed BLOB NOT NULL
		); PRAGMA user_version=2;`); err != nil {
			return fail(err)
		}
	}
	if version < 3 {
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return fail(err)
		}
		if _, err = tx.ExecContext(ctx, `ALTER TABLE connections ADD COLUMN desktop_width INTEGER NOT NULL DEFAULT 0; ALTER TABLE connections ADD COLUMN desktop_height INTEGER NOT NULL DEFAULT 0; PRAGMA user_version=3;`); err != nil {
			_ = tx.Rollback()
			return fail(err)
		}
		if err = tx.Commit(); err != nil {
			return fail(err)
		}
	}
	if _, err = db.ExecContext(ctx, preferencesSchema); err != nil {
		return fail(err)
	}
	if version < 4 {
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return fail(err)
		}
		_, err = tx.ExecContext(ctx, `CREATE TABLE connections_v4 (
			id TEXT PRIMARY KEY, name TEXT NOT NULL, protocol TEXT NOT NULL,
			host TEXT NOT NULL, port INTEGER NOT NULL CHECK(port BETWEEN 0 AND 65535),
			username TEXT NOT NULL, domain TEXT NOT NULL, group_name TEXT NOT NULL,
			updated_at TEXT NOT NULL, desktop_width INTEGER NOT NULL DEFAULT 0,
			desktop_height INTEGER NOT NULL DEFAULT 0, options_json TEXT NOT NULL DEFAULT '{}'
		); INSERT INTO connections_v4 (id,name,protocol,host,port,username,domain,group_name,updated_at,desktop_width,desktop_height)
		SELECT id,name,protocol,host,port,username,domain,group_name,updated_at,desktop_width,desktop_height FROM connections;
		DROP TABLE connections; ALTER TABLE connections_v4 RENAME TO connections; PRAGMA user_version=4;`)
		if err != nil {
			_ = tx.Rollback()
			return fail(err)
		}
		if err = tx.Commit(); err != nil {
			return fail(err)
		}
	}
	return &Store{db: db, filename: filename}, nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) List(ctx context.Context) ([]connection.Profile, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,name,protocol,host,port,username,domain,group_name,updated_at,desktop_width,desktop_height,options_json FROM connections ORDER BY group_name,name,id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]connection.Profile, 0)
	for rows.Next() {
		var p connection.Profile
		var options string
		if err := rows.Scan(&p.ID, &p.Name, &p.Protocol, &p.Host, &p.Port, &p.Username, &p.Domain, &p.Group, &p.UpdatedAt, &p.DesktopWidth, &p.DesktopHeight, &options); err != nil {
			return nil, err
		}
		if err := decodeOptions(&p.Input, options); err != nil {
			return nil, err
		}
		result = append(result, p)
	}
	return result, rows.Err()
}

func (s *Store) Save(ctx context.Context, input connection.Input) (connection.Profile, error) {
	return s.SaveWithCredential(ctx, input, func(_ connection.Profile, _ *CredentialRecord) (*CredentialRecord, error) { return nil, nil })
}

// SaveWithCredential commits profile and credential changes together. The callback
// only prepares local data; system keyring operations happen before/after this transaction.
func (s *Store) SaveWithCredential(ctx context.Context, input connection.Input, update func(connection.Profile, *CredentialRecord) (*CredentialRecord, error)) (connection.Profile, error) {
	input, err := connection.Normalize(input)
	if err != nil {
		return connection.Profile{}, err
	}
	updated := time.Now().UTC().Format(time.RFC3339Nano)
	options, err := json.Marshal(input.Options())
	if err != nil {
		return connection.Profile{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return connection.Profile{}, err
	}
	defer tx.Rollback()
	old, err := readCredential(ctx, tx, input.ID)
	if err != nil {
		return connection.Profile{}, err
	}
	if input.ID == "" {
		var random [16]byte
		if _, err = rand.Read(random[:]); err != nil {
			return connection.Profile{}, err
		}
		input.ID = hex.EncodeToString(random[:])
		_, err = tx.ExecContext(ctx, `INSERT INTO connections VALUES (?,?,?,?,?,?,?,?,?,?,?,?)`, input.ID, input.Name, input.Protocol, input.Host, input.Port, input.Username, input.Domain, input.Group, updated, input.DesktopWidth, input.DesktopHeight, string(options))
	} else {
		var result sql.Result
		result, err = tx.ExecContext(ctx, `UPDATE connections SET name=?,protocol=?,host=?,port=?,username=?,domain=?,group_name=?,updated_at=?,desktop_width=?,desktop_height=?,options_json=? WHERE id=?`, input.Name, input.Protocol, input.Host, input.Port, input.Username, input.Domain, input.Group, updated, input.DesktopWidth, input.DesktopHeight, string(options), input.ID)
		if err == nil {
			count, countErr := result.RowsAffected()
			if countErr != nil {
				err = countErr
			} else if count != 1 {
				err = errors.New("The connection does not exist; refresh the connection list")
			}
		}
	}
	if err != nil {
		return connection.Profile{}, errors.Wrap(err, "Saving the connection failed")
	}
	profile := connection.Profile{Input: input, UpdatedAt: updated}
	record, err := update(profile, old)
	if err != nil {
		return connection.Profile{}, err
	}
	if record == nil {
		_, err = tx.ExecContext(ctx, `DELETE FROM credentials WHERE profile_id=?`, input.ID)
	} else {
		_, err = tx.ExecContext(ctx, `INSERT INTO credentials VALUES (?,?,?,?,?) ON CONFLICT(profile_id) DO UPDATE SET target=excluded.target,method=excluded.method,key_id=excluded.key_id,sealed=excluded.sealed`, input.ID, record.Target, record.Method, record.KeyID, record.Sealed)
	}
	if err != nil {
		return connection.Profile{}, err
	}
	if err = tx.Commit(); err != nil {
		return connection.Profile{}, err
	}
	return profile, nil
}

// CredentialRecord contains authenticated ciphertext and nonsecret routing metadata.
type CredentialRecord struct {
	Target, Method, KeyID string
	Sealed                []byte
}

func readCredential(ctx context.Context, tx *sql.Tx, id string) (*CredentialRecord, error) {
	r := new(CredentialRecord)
	err := tx.QueryRowContext(ctx, `SELECT target,method,key_id,sealed FROM credentials WHERE profile_id=?`, id).Scan(&r.Target, &r.Method, &r.KeyID, &r.Sealed)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return r, err
}

func (s *Store) GetWithCredential(ctx context.Context, id string) (connection.Profile, *CredentialRecord, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return connection.Profile{}, nil, err
	}
	defer tx.Rollback()
	var p connection.Profile
	var options string
	err = tx.QueryRowContext(ctx, `SELECT id,name,protocol,host,port,username,domain,group_name,updated_at,desktop_width,desktop_height,options_json FROM connections WHERE id=?`, id).Scan(&p.ID, &p.Name, &p.Protocol, &p.Host, &p.Port, &p.Username, &p.Domain, &p.Group, &p.UpdatedAt, &p.DesktopWidth, &p.DesktopHeight, &options)
	if err != nil {
		return p, nil, errors.New("The connection does not exist; refresh the host list")
	}
	if err = decodeOptions(&p.Input, options); err != nil {
		return p, nil, err
	}
	r, err := readCredential(ctx, tx, id)
	return p, r, err
}

func decodeOptions(p *connection.Input, value string) error {
	var options connection.Options
	if err := json.Unmarshal([]byte(value), &options); err != nil {
		return errors.New("The session extension configuration is corrupted")
	}
	p.SetOptions(options)
	return nil
}

// Delete removes the profile and its encrypted credential in one transaction.
func (s *Store) Delete(ctx context.Context, id string) (string, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	r, err := readCredential(ctx, tx, id)
	if err != nil {
		return "", err
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM credentials WHERE profile_id=?`, id); err != nil {
		return "", err
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM connections WHERE id=?`, id); err != nil {
		return "", err
	}
	if err = tx.Commit(); err != nil {
		return "", err
	}
	if r != nil {
		return r.KeyID, nil
	}
	return "", nil
}
