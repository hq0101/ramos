package storage

import (
	"context"
	"math"
	"path/filepath"
	"sync"
	"testing"
	"ramos/internal/connection"
	"ramos/internal/preference"
)

func TestPreferencesPersistWithoutChangingProfiles(t *testing.T) {
	ctx := context.Background()
	filename := filepath.Join(t.TempDir(), "preferences.db")
	s, err := Open(ctx, filename)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	p, err := s.Save(ctx, connection.Input{Name: "existing", Protocol: connection.SSH, Host: "example.test", Port: 22, Username: "fixture"})
	if err != nil {
		t.Fatal(err)
	}
	initial, err := s.Preferences(ctx)
	if err != nil || initial.Revision != 0 || initial.Values != preference.Defaults() {
		t.Fatalf("defaults: %v %v", initial, err)
	}
	values := initial.Values
	values.Theme = "system"
	values.FontSize = 18
	values.RightClickPaste = true
	saved, err := s.SavePreferences(ctx, values, 0)
	if err != nil || saved.Revision != 1 {
		t.Fatalf("save: %v %v", saved, err)
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(ctx, filename)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	got, err := s.Preferences(ctx)
	if err != nil || got != saved {
		t.Fatalf("reopen: %v %v", got, err)
	}
	profile, _, err := s.GetWithCredential(ctx, p.ID)
	if err != nil || profile.Name != "existing" {
		t.Fatal("profile changed", err)
	}
	var version int
	if err = s.db.QueryRow("PRAGMA user_version").Scan(&version); err != nil || version != 4 {
		t.Fatal("profile schema changed", err)
	}
}

func TestPreferenceValidationAndStaleWritesPreserveSavedValues(t *testing.T) {
	ctx := context.Background()
	s, err := Open(ctx, filepath.Join(t.TempDir(), "preferences.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	values := preference.Defaults()
	saved, err := s.SavePreferences(ctx, values, 0)
	if err != nil {
		t.Fatal(err)
	}
	invalid := []func(*preference.Values){func(v *preference.Values) { v.Version = 2 }, func(v *preference.Values) { v.Theme = "unknown" }, func(v *preference.Values) { v.Language = "fr" }, func(v *preference.Values) { v.FontFamily = "unknown" }, func(v *preference.Values) { v.FontSize = 9 }, func(v *preference.Values) { v.FontSize = 29 }, func(v *preference.Values) { v.LineHeight = math.NaN() }, func(v *preference.Values) { v.LineHeight = math.Inf(1) }, func(v *preference.Values) { v.LineHeight = 2.1 }, func(v *preference.Values) { v.Scrollback = 499 }, func(v *preference.Values) { v.Scrollback = 50001 }, func(v *preference.Values) { v.CursorStyle = "unknown" }}
	for i, edit := range invalid {
		next := values
		edit(&next)
		if _, err = s.SavePreferences(ctx, next, saved.Revision); err == nil {
			t.Fatalf("invalid %d accepted", i)
		}
	}
	if _, err = s.SavePreferences(ctx, values, 0); err == nil {
		t.Fatal("duplicate first save accepted")
	}
	got, err := s.Preferences(ctx)
	if err != nil || got != saved {
		t.Fatal("invalid writes changed preferences")
	}
	next := values
	next.FontSize = 18
	if _, err = s.SavePreferences(ctx, next, 1); err != nil {
		t.Fatal(err)
	}
	if _, err = s.SavePreferences(ctx, values, 1); err == nil {
		t.Fatal("stale revision accepted")
	}
	got, err = s.Preferences(ctx)
	if err != nil || got.Values.FontSize != 18 || got.Revision != 2 {
		t.Fatal("stale write lost newer preferences")
	}
}

func TestPreferenceConcurrentWritersOnlyOneWins(t *testing.T) {
	ctx := context.Background()
	filename := filepath.Join(t.TempDir(), "preferences.db")
	s, err := Open(ctx, filename)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	other, err := Open(ctx, filename)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	if _, err = s.SavePreferences(ctx, preference.Defaults(), 0); err != nil {
		t.Fatal(err)
	}
	start := make(chan struct{})
	results := make(chan error, 2)
	var wg sync.WaitGroup
	for i, target := range []*Store{s, other} {
		wg.Add(1)
		go func(store *Store, size int) {
			defer wg.Done()
			<-start
			values := preference.Defaults()
			values.FontSize = size
			_, err := store.SavePreferences(ctx, values, 1)
			results <- err
		}(target, 16+i)
	}
	close(start)
	wg.Wait()
	close(results)
	wins := 0
	for err := range results {
		if err == nil {
			wins++
		}
	}
	if wins != 1 {
		t.Fatalf("successful writers: %d", wins)
	}
	got, err := s.Preferences(ctx)
	if err != nil || got.Revision != 2 {
		t.Fatal("unexpected revision", err)
	}
}

func TestLegacyPreferencePayloadFillsNewDefaults(t *testing.T) {
	ctx := context.Background()
	s, err := Open(ctx, filepath.Join(t.TempDir(), "preferences.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err = s.db.Exec(`INSERT INTO app_preferences(id,revision,payload) VALUES(1,1,?)`, `{"version":1,"theme":"light","fontSize":16}`); err != nil {
		t.Fatal(err)
	}
	got, err := s.Preferences(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got.Values.Language != "system" || got.Values.FontFamily != "cascadia" || got.Values.Theme != "light" || got.Values.FontSize != 16 || got.Values.CopyOnSelect {
		t.Fatalf("legacy payload not filled with defaults: %+v", got.Values)
	}
}

func TestCorruptPreferencesDoNotResetStoredData(t *testing.T) {
	ctx := context.Background()
	s, err := Open(ctx, filepath.Join(t.TempDir(), "preferences.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for _, payload := range []string{"not json", "{}", "null", `{"version":99}`} {
		if _, err = s.db.Exec(`INSERT OR REPLACE INTO app_preferences(id,revision,payload) VALUES(1,1,?)`, payload); err != nil {
			t.Fatal(err)
		}
		if _, err = s.Preferences(ctx); err == nil {
			t.Fatalf("corrupt data accepted: %s", payload)
		}
		if _, err = s.SavePreferences(ctx, preference.Defaults(), 0); err == nil {
			t.Fatal("first save overwrote corrupt row")
		}
		var actual string
		if err = s.db.QueryRow(`SELECT payload FROM app_preferences WHERE id=1`).Scan(&actual); err != nil || actual != payload {
			t.Fatal("corrupt data was silently replaced")
		}
	}
}
