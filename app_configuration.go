package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/cockroachdb/errors"
	"github.com/wailsapp/wails/v3/pkg/application"
	"ramos/internal/storage"
)

type ConfigurationPreview struct {
	Token           string              `json:"token"`
	Kind            string              `json:"kind"`
	Filename        string              `json:"filename"`
	Rows            []storage.ImportRow `json:"rows"`
	HasPreferences  bool                `json:"hasPreferences"`
	CurrentCount    int                 `json:"currentCount"`
	CredentialCount int                 `json:"credentialCount"`
}
type ConfigurationResult struct {
	Counts   storage.ImportCounts `json:"counts"`
	Backup   storage.BackupInfo   `json:"backup"`
	Restored bool                 `json:"restored"`
}
type preparedConfiguration struct {
	preview  ConfigurationPreview
	document storage.ConfigurationDocument
	restore  storage.ConfigurationState
	revision string
	expires  time.Time
}

func (a *App) ListConfigurationBackups() ([]storage.BackupInfo, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if err := a.ready(); err != nil {
		return nil, err
	}
	return a.store.ListBackups()
}
func (a *App) CreateConfigurationBackup() (storage.BackupInfo, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.ready(); err != nil {
		return storage.BackupInfo{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return a.store.Backup(ctx, "manual")
}

func (a *App) ExportConfiguration() (string, error) {
	if !a.dialogMu.TryLock() {
		return "", errors.New("Finish the open file picker first")
	}
	defer a.dialogMu.Unlock()
	if a.wails == nil {
		return "", errors.New("Export configuration in the desktop app")
	}
	dialog := a.wails.Dialog.SaveFile()
	dialog.SetOptions(&application.SaveFileDialogOptions{Title: "Export configuration (without credentials)"})
	path, err := dialog.SetFilename("ramos-config-" + time.Now().Format("20060102-150405") + ".json").AddFilter("Ramos JSON configuration", "*.json").PromptForSingleSelection()
	if err != nil {
		return "", errors.New("Cannot open the save dialog")
	}
	if path == "" {
		return "", nil
	}
	if !strings.EqualFold(filepath.Ext(path), ".json") {
		return "", errors.New("The configuration export must use the .json extension")
	}
	if strings.EqualFold(filepath.Base(path), "server-identities.json") {
		return "", errors.New("Choose a different configuration file name; server identity records must not be overwritten")
	}
	a.mu.RLock()
	defer a.mu.RUnlock()
	if err = a.ready(); err != nil {
		return "", err
	}
	readCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	state, err := a.store.Configuration(readCtx)
	if err != nil {
		return "", err
	}
	data, err := storage.EncodeConfiguration(state)
	if err != nil {
		return "", err
	}
	if err = writeConfigurationExport(path, data); err != nil {
		return "", errors.New("Saving the configuration failed; check directory permissions and disk space. The original file was kept")
	}
	return filepath.Base(path), nil
}

// The selected destination is replaced only after a complete sibling file has
// been flushed. Symlink destinations are rejected and temporary files removed.
func writeConfigurationExport(path string, data []byte) error {
	if info, err := os.Lstat(path); err == nil {
		if !info.Mode().IsRegular() {
			return errors.New("The target is not a regular file")
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	file, err := os.CreateTemp(filepath.Dir(path), ".ramos-config-*.tmp")
	if err != nil {
		return err
	}
	name := file.Name()
	defer os.Remove(name)
	if _, err = file.Write(data); err == nil {
		err = file.Sync()
	}
	closeErr := file.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(name, path)
}

func (a *App) PreviewConfigurationImport() (ConfigurationPreview, error) {
	if !a.dialogMu.TryLock() {
		return ConfigurationPreview{}, errors.New("Finish the open file picker first")
	}
	defer a.dialogMu.Unlock()
	if a.wails == nil {
		return ConfigurationPreview{}, errors.New("Import configuration in the desktop app")
	}
	path, err := a.wails.Dialog.OpenFile().SetTitle("Select a Ramos configuration").AddFilter("Ramos JSON configuration", "*.json").PromptForSingleSelection()
	if err != nil {
		return ConfigurationPreview{}, errors.New("Cannot open the file picker")
	}
	if path == "" {
		return ConfigurationPreview{}, nil
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return ConfigurationPreview{}, errors.New("Select a regular JSON configuration file")
	}
	file, err := os.Open(path)
	if err != nil {
		return ConfigurationPreview{}, errors.New("Cannot read the configuration file")
	}
	defer file.Close()
	return a.prepareConfigurationImport(filepath.Base(path), file)
}

func (a *App) prepareConfigurationImport(name string, r io.Reader) (ConfigurationPreview, error) {
	doc, err := storage.DecodeConfiguration(r)
	if err != nil {
		return ConfigurationPreview{}, err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if err = a.ready(); err != nil {
		return ConfigurationPreview{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	state, err := a.store.Configuration(ctx)
	if err != nil {
		return ConfigurationPreview{}, err
	}
	return a.prepareConfiguration(name, "import", doc, storage.ConfigurationState{}, state)
}

func (a *App) PreviewConfigurationRestore(id string) (ConfigurationPreview, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.ready(); err != nil {
		return ConfigurationPreview{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	restore, err := a.store.ReadBackup(ctx, id)
	if err != nil {
		return ConfigurationPreview{}, errors.New("Cannot read this backup; check that the file is intact")
	}
	if err = storage.ValidateRestore(&restore); err != nil {
		return ConfigurationPreview{}, err
	}
	current, err := a.store.Configuration(ctx)
	if err != nil {
		return ConfigurationPreview{}, err
	}
	doc := storage.ConfigurationDocument{Preferences: &restore.Preferences.Values}
	for _, p := range restore.Connections {
		doc.Connections = append(doc.Connections, p.Input)
	}
	return a.prepareConfiguration(id, "restore", doc, restore, current)
}

// Caller holds a.mu. Only one bounded, expiring preview is retained; applying it
// uses these reviewed bytes, never rereads a file which may have been replaced.
func (a *App) prepareConfiguration(name, kind string, doc storage.ConfigurationDocument, restore, current storage.ConfigurationState) (ConfigurationPreview, error) {
	var token [24]byte
	if _, err := rand.Read(token[:]); err != nil {
		return ConfigurationPreview{}, err
	}
	preview := ConfigurationPreview{Token: hex.EncodeToString(token[:]), Kind: kind, Filename: name, Rows: storage.PreviewConfiguration(doc, current), HasPreferences: doc.Preferences != nil, CurrentCount: len(current.Connections), CredentialCount: len(restore.Credentials)}
	a.configurationPreview = &preparedConfiguration{preview: preview, document: doc, restore: restore, revision: current.Revision(), expires: time.Now().Add(15 * time.Minute)}
	return preview, nil
}

func (a *App) DiscardConfigurationPreview(token string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.configurationPreview != nil && a.configurationPreview.preview.Token == token {
		a.configurationPreview = nil
	}
}

func (a *App) ApplyConfigurationPreview(token string, choices []storage.ImportChoice, includePreferences bool) (ConfigurationResult, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	var result ConfigurationResult
	if err := a.ready(); err != nil {
		return result, err
	}
	pending := a.configurationPreview
	if pending == nil || pending.preview.Token != token || time.Now().After(pending.expires) {
		return result, errors.New("The preview has expired; select the configuration file or backup again")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	current, err := a.store.Configuration(ctx)
	if err != nil {
		return result, err
	}
	if current.Revision() != pending.revision {
		return result, errors.New("The configuration has changed; reload the import or restore preview")
	}
	var next storage.ConfigurationState
	var changed []string
	reason := pending.preview.Kind
	if reason == "restore" {
		next = pending.restore
		result.Restored = true
		result.Counts.Replaced = len(next.Connections)
	} else {
		next, result.Counts, changed, err = storage.BuildImport(pending.document, current, choices, includePreferences)
		if err != nil {
			return result, err
		}
	}
	// Backup failure is fatal: no configuration writes have occurred yet.
	result.Backup, err = a.store.Backup(ctx, reason)
	if err != nil {
		return ConfigurationResult{}, errors.Wrap(err, "The pre-operation backup failed; the configuration has not been modified")
	}
	if err = a.store.ApplyConfiguration(ctx, pending.revision, next); err != nil {
		return ConfigurationResult{}, errors.Wrap(err, "The configuration could not be applied; preview again. The original configuration is unchanged")
	}
	if result.Restored {
		a.credentials.Close()
	} else {
		a.credentials.Forget(changed)
	}
	a.configurationPreview = nil
	return result, nil
}
