package storage

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/cockroachdb/errors"
	"ramos/internal/preference"
)

// This independent table is additive: existing version-3 clients can continue
// to read profiles and credentials without understanding display preferences.
const preferencesSchema = `CREATE TABLE IF NOT EXISTS app_preferences (
 id INTEGER PRIMARY KEY CHECK(id=1), revision INTEGER NOT NULL, payload TEXT NOT NULL
);`

func (s *Store) Preferences(ctx context.Context) (preference.Snapshot, error) {
	result := preference.Snapshot{Values: preference.Defaults()}
	var raw string
	err := s.db.QueryRowContext(ctx, `SELECT revision,payload FROM app_preferences WHERE id=1`).Scan(&result.Revision, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		return result, nil
	}
	if err != nil {
		return preference.Snapshot{}, errors.New("Unable to read application preferences; check the configuration store")
	}
	// Decode over defaults so payloads saved before a field existed stay valid;
	// version must still be present explicitly, so "null"/"{}" stay rejected.
	result.Values = preference.Defaults()
	result.Values.Version = 0
	if len(raw) > 8192 || json.Unmarshal([]byte(raw), &result.Values) != nil || result.Revision < 1 {
		return preference.Snapshot{}, errors.New("Application preferences are unreadable; keep the configuration store and check the file")
	}
	if err = result.Values.Validate(); err != nil {
		return preference.Snapshot{}, err
	}
	return result, nil
}

// Optimistic revision checks prevent a second client or a stale dialog from
// silently overwriting settings saved by another window.
func (s *Store) SavePreferences(ctx context.Context, values preference.Values, revision int64) (preference.Snapshot, error) {
	if err := values.Validate(); err != nil {
		return preference.Snapshot{}, err
	}
	if revision < 0 || revision >= 1<<52 {
		return preference.Snapshot{}, errors.New("Invalid preferences revision; reload and try again")
	}
	raw, err := json.Marshal(values)
	if err != nil {
		return preference.Snapshot{}, err
	}
	var saved sql.Result
	if revision == 0 {
		saved, err = s.db.ExecContext(ctx, `INSERT INTO app_preferences(id,revision,payload) VALUES(1,1,?) ON CONFLICT(id) DO NOTHING`, string(raw))
	} else {
		saved, err = s.db.ExecContext(ctx, `UPDATE app_preferences SET revision=revision+1,payload=? WHERE id=1 AND revision=?`, string(raw), revision)
	}
	if err != nil {
		return preference.Snapshot{}, errors.New("Unable to save application preferences; check store permissions and disk space")
	}
	n, err := saved.RowsAffected()
	if err != nil {
		return preference.Snapshot{}, err
	}
	if n != 1 {
		return preference.Snapshot{}, errors.New("Preferences were changed by another window; reload before saving")
	}
	return preference.Snapshot{Revision: revision + 1, Values: values}, nil
}
