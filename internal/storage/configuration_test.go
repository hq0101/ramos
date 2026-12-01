package storage

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ramos/internal/connection"
	"ramos/internal/preference"
)

func configStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(context.Background(), filepath.Join(t.TempDir(), "connections.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}
func configInput(id, name string) connection.Input {
	return connection.Input{ID: id, Name: name, Protocol: connection.SSH, Host: "example.test", Port: 22, Username: "fixture", Group: "test"}
}
func configState(inputs ...connection.Input) ConfigurationState {
	s := ConfigurationState{Preferences: preference.Snapshot{Values: preference.Defaults()}, Credentials: map[string]CredentialRecord{}}
	for _, p := range inputs {
		s.Connections = append(s.Connections, connection.Profile{Input: p, UpdatedAt: "2026-10-21T00:00:00Z"})
	}
	return s
}
func configDoc(inputs ...connection.Input) ConfigurationDocument {
	return ConfigurationDocument{Format: "xterm-deck-config", Version: 1, Connections: inputs}
}
func mustState(t *testing.T, s *Store) ConfigurationState {
	t.Helper()
	state, err := s.Configuration(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return state
}
func seedConfig(t *testing.T, s *Store, state ConfigurationState) {
	t.Helper()
	if err := s.ApplyConfiguration(context.Background(), mustState(t, s).Revision(), state); err != nil {
		t.Fatal(err)
	}
}

func TestConfigurationPortableRoundTripExcludesCredentialAndKeepsNewOptions(t *testing.T) {
	jump := configInput("jump", "跳板")
	target := configInput("target", "内网服务器")
	target.JumpProfileID = "jump"
	target.Tunnels = []connection.Tunnel{{ID: "t", Kind: "dynamic", BindHost: "127.0.0.1", BindPort: 1080}}
	serial := connection.Input{ID: "serial", Name: "串口", Protocol: connection.Serial, Serial: &connection.SerialOptions{Device: "COM7", BaudRate: 9600}}
	ftp := configInput("ftps", "文件服务")
	ftp.Protocol = connection.FTPS
	ftp.FTPSMode = "implicit"
	ftp.Port = 990
	state := configState(jump, target, serial, ftp)
	state.Credentials["target"] = CredentialRecord{Target: "secret-routing-metadata", Method: "password", KeyID: "private-key-id", Sealed: []byte("credential-bytes")}
	raw, err := EncodeConfiguration(state)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"secret-routing-metadata", "private-key-id", "credential-bytes", "sealed", "password", "fingerprint"} {
		if bytes.Contains(raw, []byte(secret)) {
			t.Fatal("export leaked", secret)
		}
	}
	doc, err := DecodeConfiguration(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Connections) != 4 || doc.Connections[1].JumpProfileID != "jump" || len(doc.Connections[1].Tunnels) != 1 || doc.Connections[2].Port != 0 || doc.Connections[3].FTPSMode != "implicit" {
		t.Fatal("options lost", doc)
	}
	if doc.Preferences == nil || *doc.Preferences != preference.Defaults() {
		t.Fatal("preferences lost")
	}
}

func TestConfigurationRejectsMalformedFutureSecretOversizedAndBrokenGraph(t *testing.T) {
	good, _ := json.Marshal(configDoc(configInput("a", "a")))
	cases := map[string][]byte{
		"extra password": bytes.Replace(good, []byte(`"name":"a"`), []byte(`"password":"DO_NOT_ECHO_SECRET","name":"a"`), 1),
		"future":         bytes.Replace(good, []byte(`"version":1`), []byte(`"version":9`), 1),
		"trailing":       append(append([]byte{}, good...), []byte(` {}`)...),
		"too large":      bytes.Repeat([]byte(" "), MaxConfigurationBytes+1),
		"invalid utf8":   {0xff},
	}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := DecodeConfiguration(bytes.NewReader(raw))
			if err == nil {
				t.Fatal("accepted")
			}
			if strings.Contains(err.Error(), "DO_NOT_ECHO_SECRET") {
				t.Fatal("error leaked unknown secret")
			}
		})
	}
	a, b := configInput("a", "a"), configInput("b", "b")
	for name, inputs := range map[string][]connection.Input{"duplicate": {a, a}, "missing": {func() connection.Input { x := a; x.JumpProfileID = "missing"; return x }()}, "cycle": {func() connection.Input { x := a; x.JumpProfileID = "b"; return x }(), func() connection.Input { x := b; x.JumpProfileID = "a"; return x }()}} {
		t.Run(name, func(t *testing.T) {
			raw, _ := json.Marshal(configDoc(inputs...))
			if _, err := DecodeConfiguration(bytes.NewReader(raw)); err == nil {
				t.Fatal("accepted")
			}
		})
	}
}

func TestConfigurationCopyRemapsJumpReferencesAndNames(t *testing.T) {
	hop := configInput("hop", "hop")
	target := configInput("target", "target")
	target.JumpProfileID = "hop"
	current := configState(hop, target)
	doc := configDoc(hop, target)
	next, counts, _, err := BuildImport(doc, current, []ImportChoice{{ID: "target", Action: "copy"}, {ID: "hop", Action: "copy"}}, false)
	if err != nil {
		t.Fatal(err)
	}
	if counts.Added != 2 || len(next.Connections) != 4 {
		t.Fatal(counts)
	}
	newHop, newTarget := next.Connections[2], next.Connections[3]
	if newHop.ID == hop.ID || newTarget.ID == target.ID || newTarget.JumpProfileID != newHop.ID || newHop.Name == hop.Name {
		t.Fatal("copy broke graph", next)
	}
	if current.Connections[1].JumpProfileID != "hop" {
		t.Fatal("mutated source")
	}
}

func TestConfigurationSkipDependenciesConflictReplacementAndCycle(t *testing.T) {
	hop := configInput("hop", "hop")
	target := configInput("target", "target")
	target.JumpProfileID = "hop"
	if _, _, _, err := BuildImport(configDoc(hop, target), configState(), []ImportChoice{{"hop", "skip"}, {"target", "add"}}, false); err == nil {
		t.Fatal("accepted missing hop")
	}
	current := configState(hop)
	current.Credentials[hop.ID] = CredentialRecord{Method: "password", Target: "fixture", KeyID: "key", Sealed: []byte{1}}
	next, counts, _, err := BuildImport(configDoc(hop, target), current, []ImportChoice{{"hop", "skip"}, {"target", "add"}}, false)
	if err != nil || counts.Skipped != 1 || next.Connections[1].JumpProfileID != "hop" || len(next.Credentials) != 1 {
		t.Fatal(counts, err)
	}
	replaced := hop
	replaced.ID = "other"
	replaced.Host = "changed.example"
	next, counts, changed, err := BuildImport(configDoc(replaced), current, []ImportChoice{{"other", "replace"}}, false)
	if err != nil || counts.Replaced != 1 || next.Connections[0].ID != "hop" || len(next.Credentials) != 0 || changed[0] != "hop" {
		t.Fatal(counts, err)
	}
	// Replacing a hop with a new dependency can create a cycle with a skipped
	// local target even though the imported document alone is acyclic.
	current = configState(hop, target)
	incomingHop := hop
	incomingHop.JumpProfileID = "target"
	incomingTarget := target
	incomingTarget.JumpProfileID = ""
	if _, _, _, err := BuildImport(configDoc(incomingHop, incomingTarget), current, []ImportChoice{{"hop", "replace"}, {"target", "skip"}}, false); err == nil {
		t.Fatal("accepted combined cycle")
	}
}

func TestConfigurationNameConflictsRequireExplicitChoicesAndPreviewCurrentParameters(t *testing.T) {
	a, b := configInput("a", "same-name"), configInput("b", "same-name")
	b.Host = "other.example"
	doc := configDoc(a, b)
	rows := PreviewConfiguration(doc, configState())
	for _, row := range rows {
		if row.Conflict != "Same name in group within the file" || row.CanReplace {
			t.Fatal("ambiguous imported name not identified")
		}
	}
	if _, _, _, err := BuildImport(doc, configState(), []ImportChoice{{"a", "add"}, {"b", "add"}}, false); err == nil {
		t.Fatal("ambiguous additions accepted")
	}
	next, _, _, err := BuildImport(doc, configState(), []ImportChoice{{"a", "copy"}, {"b", "copy"}}, false)
	if err != nil || len(next.Connections) != 2 || next.Connections[0].Name == next.Connections[1].Name {
		t.Fatal("copy did not disambiguate imported names", err)
	}
	rows = PreviewConfiguration(configDoc(b), configState(a))
	if rows[0].Conflict != "Same name in group" || rows[0].ExistingProfile == nil || rows[0].ExistingProfile.Host != a.Host {
		t.Fatal("replacement preview missing current parameters")
	}
}

func TestConfigurationSnapshotIncludesWALAndRestorePreservesCiphertext(t *testing.T) {
	ctx := context.Background()
	s := configStore(t)
	if _, err := s.db.Exec("PRAGMA journal_mode=WAL; PRAGMA wal_autocheckpoint=0;"); err != nil {
		t.Fatal(err)
	}
	original := configState(configInput("a", "before"))
	original.Preferences.Values.Theme = "light"
	original.Credentials["a"] = CredentialRecord{Target: "binding", Method: "password", KeyID: "system-key", Sealed: []byte{1, 2, 3, 4}}
	seedConfig(t, s, original)
	before := mustState(t, s)
	backup, err := s.Backup(ctx, "manual")
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := s.ReadBackup(ctx, backup.ID)
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Revision() != before.Revision() {
		t.Fatal("inconsistent WAL backup")
	}
	seedConfig(t, s, configState(configInput("b", "after")))
	current := mustState(t, s)
	if err = s.ApplyConfiguration(ctx, current.Revision(), snapshot); err != nil {
		t.Fatal(err)
	}
	restored := mustState(t, s)
	if restored.Connections[0].Name != "before" || restored.Preferences.Values.Theme != "light" || restored.Preferences.Revision <= current.Preferences.Revision || !bytes.Equal(restored.Credentials["a"].Sealed, []byte{1, 2, 3, 4}) {
		t.Fatal("restore incomplete", restored)
	}
	list, err := s.ListBackups()
	if err != nil || len(list) != 1 || list[0].ID != backup.ID {
		t.Fatal(list, err)
	}
	if _, err = s.ReadBackup(ctx, "../connections.db"); err == nil {
		t.Fatal("path traversal allowed")
	}
}

func TestConfigurationAtomicRollbackAndStalePreviewAcrossClients(t *testing.T) {
	ctx := context.Background()
	s := configStore(t)
	seedConfig(t, s, configState(configInput("a", "before")))
	expected := mustState(t, s)
	other, err := Open(ctx, s.filename)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	if _, err = other.SavePreferences(ctx, preference.Defaults(), expected.Preferences.Revision); err != nil {
		t.Fatal(err)
	}
	if err = s.ApplyConfiguration(ctx, expected.Revision(), configState(configInput("b", "after"))); err == nil {
		t.Fatal("stale revision accepted")
	}
	expected = mustState(t, s)
	if _, err = s.db.Exec(`CREATE TRIGGER reject_configuration BEFORE INSERT ON connections WHEN NEW.id='bad' BEGIN SELECT RAISE(ABORT,'test write failure'); END`); err != nil {
		t.Fatal(err)
	}
	if err = s.ApplyConfiguration(ctx, expected.Revision(), configState(configInput("ok", "ok"), configInput("bad", "bad"))); err == nil {
		t.Fatal("trigger failure ignored")
	}
	if mustState(t, s).Revision() != expected.Revision() {
		t.Fatal("partial writes escaped rollback")
	}
}

func TestUpgradeBackupFailureLeavesSchemaAndSuccessfulBackupRestoresOldSchema(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	path := filepath.Join(dir, "connections.db")
	s, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	seedConfig(t, s, configState(configInput("a", "old")))
	if _, err = s.db.Exec("ALTER TABLE connections DROP COLUMN options_json; PRAGMA user_version=3;"); err != nil {
		t.Fatal(err)
	}
	s.Close()
	if err = os.WriteFile(filepath.Join(dir, "backups"), []byte("not a directory"), 0600); err != nil {
		t.Fatal(err)
	}
	if bad, err := Open(ctx, path); err == nil {
		bad.Close()
		t.Fatal("migration ignored backup failure")
	}
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	var version int
	err = raw.QueryRow("PRAGMA user_version").Scan(&version)
	raw.Close()
	if err != nil || version != 3 {
		t.Fatal("schema changed", version, err)
	}
	if err = os.Remove(filepath.Join(dir, "backups")); err != nil {
		t.Fatal(err)
	}
	s, err = Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	list, err := s.ListBackups()
	if err != nil || len(list) != 1 || list[0].Reason != "upgrade" {
		t.Fatal(list, err)
	}
	old, err := s.ReadBackup(ctx, list[0].ID)
	if err != nil || len(old.Connections) != 1 || old.Connections[0].Name != "old" {
		t.Fatal(old, err)
	}
	if err = ValidateRestore(&old); err != nil {
		t.Fatal(err)
	}
}
