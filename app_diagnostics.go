package main

import (
	"encoding/json"
	"github.com/cockroachdb/errors"
	"github.com/wailsapp/wails/v3/pkg/application"
	"os"
	"path/filepath"
	"runtime"
	"time"
	"ramos/internal/diagnostic"
	"ramos/internal/remote"
)

type DiagnosticReport struct {
	Schema          int                   `json:"schema"`
	GeneratedAt     string                `json:"generatedAt"`
	App             AppInfo               `json:"app"`
	Journal         diagnostic.Snapshot   `json:"journal"`
	Remote          remote.ResourceCounts `json:"remote"`
	Terminals       int                   `json:"terminals"`
	ActiveTerminals int                   `json:"activeTerminals"`
	Goroutines      int                   `json:"goroutines"`
	GoHeapBytes     uint64                `json:"goHeapBytes"`
}

func (a *App) GetDiagnostics() DiagnosticReport {
	r := DiagnosticReport{Schema: 1, GeneratedAt: time.Now().Format(time.RFC3339Nano), App: a.GetAppInfo()}
	if a.diagnostics != nil {
		r.Journal = a.diagnostics.Snapshot()
	}
	r.Terminals, r.ActiveTerminals = a.terminals.Counts()
	if s, err := a.remoteService(); err == nil {
		r.Remote = s.Counts()
	}
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	r.GoHeapBytes = m.HeapAlloc
	r.Goroutines = runtime.NumGoroutine()
	return r
}

// Export only a report produced here, never frontend-supplied content or a path.
func (a *App) ExportDiagnostics() (string, error) {
	if !a.dialogMu.TryLock() {
		return "", errors.New("Finish the open file picker first")
	}
	defer a.dialogMu.Unlock()
	if a.wails == nil {
		return "", errors.New("Export diagnostics in the desktop app")
	}
	dialog := a.wails.Dialog.SaveFile()
	dialog.SetOptions(&application.SaveFileDialogOptions{Title: "Export redacted diagnostics report"})
	path, err := dialog.SetFilename("ramos-diagnostics-" + time.Now().Format("20060102-150405") + ".json").AddFilter("JSON diagnostics report", "*.json").PromptForSingleSelection()
	if err != nil {
		return "", errors.New("Cannot open the save dialog; try again")
	}
	if path == "" {
		return "", nil
	}
	data, err := json.MarshalIndent(a.GetDiagnostics(), "", "  ")
	if err != nil {
		return "", errors.New("Cannot generate the diagnostics report")
	}
	if err = os.WriteFile(path, append(data, '\n'), 0600); err != nil {
		return "", errors.New("Cannot save the report; check target directory permissions and disk space")
	}
	return filepath.Base(path), nil
}
