package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/zalando/go-keyring"
	"ramos/internal/connection"
	"ramos/internal/credential"
	"ramos/internal/storage"
)

type configurationTestKeys map[string]string

func (k configurationTestKeys) Set(_, id, value string) error { k[id] = value; return nil }
func (k configurationTestKeys) Get(_, id string) (string, error) {
	v, ok := k[id]
	if !ok {
		return "", keyring.ErrNotFound
	}
	return v, nil
}
func (k configurationTestKeys) Delete(_, id string) error { delete(k, id); return nil }
func configurationJSON(t *testing.T, p connection.Input) []byte {
	t.Helper()
	raw, err := json.Marshal(storage.ConfigurationDocument{Format: "xterm-deck-config", Version: 1, Connections: []connection.Input{p}})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestConfigurationApplyBacksUpClearsReplacedCredentialAndRestoresCipher(t *testing.T) {
	app, _ := newSSHIntegrationApp(t)
	keys := configurationTestKeys{}
	app.credentials = credential.New(app.store, keys)
	saved, err := app.SaveConnectionWithCredential(connection.Input{Name: "original", Protocol: connection.SSH, Host: "example.test", Port: 22, Username: "fixture"}, credential.Update{Action: "replace", Scope: "system", Secret: credential.Secret{Method: "password", Password: "fixture-sensitive"}})
	if err != nil {
		t.Fatal(err)
	}
	original := saved.Profile.Input
	incoming := original
	incoming.Host = "changed.example"
	preview, err := app.prepareConfigurationImport("fixture.json", bytes.NewReader(configurationJSON(t, incoming)))
	if err != nil {
		t.Fatal(err)
	}
	visible, _ := json.Marshal(preview)
	if bytes.Contains(visible, []byte("fixture-sensitive")) {
		t.Fatal("secret in preview")
	}
	if p, _, err := app.store.GetWithCredential(context.Background(), original.ID); err != nil || p.Host != original.Host {
		t.Fatal("preview wrote configuration")
	}
	result, err := app.ApplyConfigurationPreview(preview.Token, []storage.ImportChoice{{ID: original.ID, Action: "replace"}}, false)
	if err != nil {
		t.Fatal(err)
	}
	if result.Counts.Replaced != 1 || result.Backup.Reason != "import" {
		t.Fatal(result)
	}
	if status, err := app.GetCredentialStatus(incoming); err != nil || status.Available {
		t.Fatal("replacement inherited credential", status, err)
	}
	if _, err = app.ApplyConfigurationPreview(preview.Token, nil, false); err == nil {
		t.Fatal("preview replay allowed")
	}
	restore, err := app.PreviewConfigurationRestore(result.Backup.ID)
	if err != nil {
		t.Fatal(err)
	}
	if restore.CredentialCount != 1 || restore.Kind != "restore" {
		t.Fatal(restore)
	}
	recovered, err := app.ApplyConfigurationPreview(restore.Token, nil, true)
	if err != nil || !recovered.Restored || recovered.Backup.Reason != "restore" {
		t.Fatal(recovered, err)
	}
	secret, err := app.credentials.Resolve(context.Background(), original)
	if err != nil || secret.Password != "fixture-sensitive" {
		t.Fatal("local encrypted credential not restored", err)
	}
}

func TestConfigurationPreviewCancellationExpiryAndFailureDoNotWrite(t *testing.T) {
	app, _ := newSSHIntegrationApp(t)
	p := saveSSHIntegrationProfile(t, app, "original", "example.test", "", "session-secret")
	incoming := p
	incoming.Name = "imported"
	open := func() ConfigurationPreview {
		t.Helper()
		v, err := app.prepareConfigurationImport("fixture.json", bytes.NewReader(configurationJSON(t, incoming)))
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	preview := open()
	app.DiscardConfigurationPreview(preview.Token)
	if _, err := app.ApplyConfigurationPreview(preview.Token, nil, false); err == nil {
		t.Fatal("discarded preview usable")
	}
	preview = open()
	app.configurationPreview.expires = time.Now().Add(-time.Second)
	if _, err := app.ApplyConfigurationPreview(preview.Token, nil, false); err == nil {
		t.Fatal("expired preview usable")
	}
	preview = open()
	original, err := app.store.Configuration(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	blocker := filepath.Join(os.Getenv("RAMOS_DATA_DIR"), "backups")
	if err = os.WriteFile(blocker, []byte("blocked"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = app.ApplyConfigurationPreview(preview.Token, []storage.ImportChoice{{ID: p.ID, Action: "replace"}}, false); err == nil {
		t.Fatal("applied without backup")
	}
	after, err := app.store.Configuration(context.Background())
	if err != nil || after.Revision() != original.Revision() {
		t.Fatal("backup failure wrote data", err)
	}
	if secret, err := app.credentials.Resolve(context.Background(), p); err != nil || secret.Password != "session-secret" {
		t.Fatal("backup failure lost memory secret", err)
	}
	if err = os.Remove(blocker); err != nil {
		t.Fatal(err)
	}
	if _, err = app.ApplyConfigurationPreview(preview.Token, []storage.ImportChoice{{ID: p.ID, Action: "replace"}}, false); err != nil {
		t.Fatal(err)
	}
	if status, err := app.GetCredentialStatus(incoming); err != nil || status.Available {
		t.Fatal("import retained memory secret", err)
	}
}

func TestConfigurationPreviewDoesNotOverwriteSubsequentEdit(t *testing.T) {
	app, _ := newSSHIntegrationApp(t)
	p := saveSSHIntegrationProfile(t, app, "original", "example.test", "", "")
	incoming := p
	incoming.Name = "imported"
	preview, err := app.prepareConfigurationImport("fixture.json", bytes.NewReader(configurationJSON(t, incoming)))
	if err != nil {
		t.Fatal(err)
	}
	p.Name = "newer edit"
	if _, err = app.SaveConnectionWithCredential(p, credential.Update{Action: "keep"}); err != nil {
		t.Fatal(err)
	}
	if _, err = app.ApplyConfigurationPreview(preview.Token, []storage.ImportChoice{{ID: p.ID, Action: "replace"}}, false); err == nil {
		t.Fatal("stale preview applied")
	}
	list, err := app.ListConfigurationBackups()
	if err != nil || len(list) != 0 {
		t.Fatal("stale request created backup", err)
	}
	current, _, err := app.store.GetWithCredential(context.Background(), p.ID)
	if err != nil || current.Name != "newer edit" {
		t.Fatal(current, err)
	}
}

func TestConfigurationExportReplacesCompleteFileAndPreservesInvalidDestination(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	if err := os.WriteFile(path, []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := writeConfigurationExport(path, []byte("new-complete")); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != "new-complete" {
		t.Fatal(string(got), err)
	}
	directory := filepath.Join(dir, "directory")
	if err = os.Mkdir(directory, 0700); err != nil {
		t.Fatal(err)
	}
	if err = writeConfigurationExport(directory, []byte("bad")); err == nil {
		t.Fatal("replaced directory")
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 2 {
		t.Fatal("temporary file left", err)
	}
}
