package main

import (
	"encoding/json"
	"strings"
	"encoding/base64"
	"io"
	"context"
	"github.com/cockroachdb/errors"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"ramos/internal/connection"
	"ramos/internal/credential"
	"ramos/internal/diagnostic"
	"ramos/internal/remote"
	"ramos/internal/storage"
	"ramos/internal/terminal"
	"github.com/hq0101/zmodem-go"
)

// App exposes application operations and a bounded local-terminal pull transport.
// Remote frame buffers will require a separately measured transport boundary.
type App struct {
	ctx                  context.Context
	wails                *application.App
	dialogMu             sync.Mutex
	mu                   sync.RWMutex
	store                *storage.Store
	credentials          *credential.Vault
	startupErr           error
	terminals            *terminal.Manager
	remote               *remote.Service
	remoteErr            error
	diagnostics          *diagnostic.Journal
	configurationPreview *preparedConfiguration
	dataDir              string
}

type AppInfo struct {
	Name                     string `json:"name"`
	Version                  string `json:"version"`
	Platform                 string `json:"platform"`
	GoVersion                string `json:"goVersion"`
	StorageReady             bool   `json:"storageReady"`
	ProtocolConnectionsReady bool   `json:"protocolConnectionsReady"`
}

func NewApp() *App {
	j := diagnostic.New()
	return &App{diagnostics: j, terminals: terminal.NewManager(j)}
}

func (a *App) attach(app *application.App) { a.wails = app }

func (a *App) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	a.startup(ctx)
	return nil
}

func (a *App) ServiceShutdown() error {
	a.shutdown(context.Background())
	return nil
}

func (a *App) startup(ctx context.Context) {
	a.mu.Lock()
	defer a.mu.Unlock()
	defer func() { a.diagnostics.Record("startup", "App", "", errors.Join(a.startupErr, a.remoteErr), 0) }()
	a.ctx = ctx
	dir := os.Getenv("RAMOS_DATA_DIR")
	if dir == "" {
		base, err := os.UserConfigDir()
		if err != nil {
			a.startupErr = err
			return
		}
		dir = filepath.Join(base, "ramos")
		// Pre-rename installs keep their database, trust pins and backups here;
		// fall back to the old directory if the move cannot happen.
		if _, err := os.Stat(dir); os.IsNotExist(err) {
			for _, name := range []string{"fleetdeck", "xterm-deck"} {
				old := filepath.Join(base, name)
				if _, oerr := os.Stat(old); oerr == nil {
					if rerr := os.Rename(old, dir); rerr != nil {
						// Indexers or sync clients can hold the old directory open
						// and deny renames; copying leaves the old tree as backup.
						if cerr := copyTree(old, dir); cerr != nil {
							dir = old
						}
					}
					break
				}
			}
		}
	}
	a.dataDir = dir
	a.store, a.startupErr = storage.Open(ctx, filepath.Join(dir, "connections.db"))
	if a.startupErr == nil {
		a.credentials = credential.New(a.store, credential.SystemKeyring{})
	}
	trust, err := remote.NewTrust(filepath.Join(dir, "server-identities.json"))
	a.remoteErr = err
	if err == nil {
		a.remote = remote.NewService(trust, a.terminals, a.diagnostics)
		a.remote.SetAutoClipboard(func() bool { snap, err := a.GetPreferences(); return err == nil && snap.Values.RDPAutoClipboard })
		a.remote.SetVNCOptions(func() remote.VNCOptions { snap, err := a.GetPreferences(); if err != nil { return remote.DefaultVNCOptions() }; return remote.VNCOptions{Compression: snap.Values.VNCCompression, Quality: snap.Values.VNCQuality, LocalCursor: snap.Values.VNCLocalCursor} })
	}
}

func (a *App) shutdown(context.Context) {
	defer func() { a.diagnostics.Record("shutdown", "App", "", nil, 0) }()
	if a.remote != nil {
		a.remote.CloseAll()
	}
	a.terminals.CloseAll()
	a.mu.Lock()
	defer a.mu.Unlock()
	a.configurationPreview = nil
	if a.credentials != nil {
		a.credentials.Close()
		a.credentials = nil
	}
	if a.store != nil {
		_ = a.store.Close()
		a.store = nil
	}
}

func (a *App) remoteService() (*remote.Service, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.remoteErr != nil {
		return nil, a.remoteErr
	}
	if a.remote == nil {
		return nil, errors.New("The remote session service is not ready yet")
	}
	return a.remote, nil
}
func (a *App) ProbeRemoteIdentity(id string, p connection.Input) (remote.Identity, error) {
	s, err := a.remoteService()
	if err != nil {
		return remote.Identity{}, err
	}
	p, err = connection.Normalize(p)
	if err != nil {
		return remote.Identity{}, err
	}
	return s.ProbeResolved(id, p, func(ctx context.Context) ([]remote.SSHJump, error) { return a.resolveJumpsContext(ctx, p, s) })
}
func (a *App) ConnectRemote(r remote.ConnectRequest) (remote.SessionInfo, error) {
	r.Credentials.Jumps = nil // Jump secrets are resolved only from the desktop vault.
	p, err := connection.Normalize(r.Profile)
	if err != nil {
		return remote.SessionInfo{}, err
	}
	r.Profile = p
	s, err := a.remoteService()
	if err != nil {
		return remote.SessionInfo{}, err
	}
	return s.ConnectResolved(r, func(ctx context.Context, request *remote.ConnectRequest) error {
		if request.UseSavedCredential {
			secret, err := a.resolveCredentialContext(ctx, request.Profile)
			if err != nil {
				return err
			}
			request.Credentials.Password, request.Credentials.PrivateKey, request.Credentials.Passphrase = secret.Password, secret.PrivateKey, secret.Passphrase
		}
		var err error
		request.Credentials.Jumps, err = a.resolveJumpsContext(ctx, request.Profile, s)
		return err
	})
}
func (a *App) CancelRemoteConnect(id string) {
	if s, err := a.remoteService(); err == nil {
		s.Cancel(id)
	}
}
func (a *App) PendingRemoteChallenge(id string) *remote.InteractiveChallenge {
	s, err := a.remoteService()
	if err != nil {
		return nil
	}
	return s.PendingChallenge(id)
}
func (a *App) RespondRemoteChallenge(id string, answers []string) error {
	s, err := a.remoteService()
	if err != nil {
		return err
	}
	return s.RespondChallenge(id, answers)
}
func (a *App) CloseRemote(id string) error {
	s, err := a.remoteService()
	if err != nil {
		return err
	}
	return s.Close(id)
}
func (a *App) GetDesktopTransport(id string) (remote.DesktopTransport, error) {
	s, err := a.remoteService()
	if err != nil {
		return remote.DesktopTransport{}, err
	}
	return s.DesktopTransport(id)
}
func (a *App) SendDesktopInput(id string, v remote.DesktopInput) error {
	s, err := a.remoteService()
	if err != nil {
		return err
	}
	return s.DesktopInput(id, v)
}
func (a *App) assets() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s, err := a.remoteService()
		if err != nil {
			http.NotFound(w, r)
			return
		}
		s.ServeFrame(w, r)
	})
}
func (a *App) ListLocalFiles(dir string) (remote.Directory, error) { return remote.LocalDirectory(dir) }
func (a *App) ListRemoteFiles(id, dir string) (remote.Directory, error) {
	s, err := a.remoteService()
	if err != nil {
		return remote.Directory{}, err
	}
	return s.ListFiles(id, dir)
}
func (a *App) StartFileTransfer(id, direction, local, remotePath string) (remote.Transfer, error) {
	s, err := a.remoteService()
	if err != nil {
		return remote.Transfer{}, err
	}
	return s.StartTransfer(id, direction, local, remotePath)
}
func (a *App) ListFileTransfers(id string) ([]remote.Transfer, error) {
	s, err := a.remoteService()
	if err != nil {
		return nil, err
	}
	return s.Transfers(id)
}
func (a *App) CancelFileTransfer(id, jobID string) error {
	s, err := a.remoteService()
	if err != nil {
		return err
	}
	return s.CancelTransfer(id, jobID)
}

func (a *App) ListLocalShells() []terminal.Shell { return terminal.Shells() }
func (a *App) OpenLocalTerminal(options terminal.Options) (info terminal.Info, err error) {
	start := time.Now()
	defer func() { a.diagnostics.Record("connect", "Local", info.ID, err, time.Since(start)) }()
	return a.terminals.Open(options)
}
func (a *App) ReadTerminal(id string) (terminal.Output, error) { return a.terminals.Pull(id) }
func (a *App) WriteTerminal(id, data string) error             { return a.terminals.Write(id, data) }
func (a *App) StartTerminalLog(id, path string) error          { return a.terminals.StartLog(id, path) }
func (a *App) StopTerminalLog(id string) error                 { return a.terminals.StopLog(id) }
func (a *App) SaveImage(suggested, dataURL string) (string, error) {
	if !a.dialogMu.TryLock() {
		return "", errors.New("Finish the open file picker first")
	}
	if a.wails == nil {
		a.dialogMu.Unlock()
		return "", errors.New("Save the screenshot in the desktop app")
	}
	defer a.dialogMu.Unlock()
	dialog := a.wails.Dialog.SaveFile()
	dialog.SetOptions(&application.SaveFileDialogOptions{Title: "Save desktop screenshot"})
	path, err := dialog.SetFilename(suggested).AddFilter("PNG image", "*.png").PromptForSingleSelection()
	if err != nil || path == "" {
		return "", err
	}
	const prefix = "data:image/png;base64,"
	if !strings.HasPrefix(dataURL, prefix) {
		return "", errors.New("Invalid screenshot data")
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(dataURL, prefix))
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(path, raw, 0600); err != nil {
		return "", err
	}
	return path, nil
}
func (a *App) ChooseTerminalLogPath(suggested string) (string, error) {
	if !a.dialogMu.TryLock() {
		return "", errors.New("Finish the open file picker first")
	}
	if a.wails == nil {
		a.dialogMu.Unlock()
		return "", errors.New("Start the terminal log in the desktop app")
	}
	defer a.dialogMu.Unlock()
	dialog := a.wails.Dialog.SaveFile()
	dialog.SetOptions(&application.SaveFileDialogOptions{Title: "Start terminal log"})
	return dialog.SetFilename(suggested).AddFilter("Terminal log", "*.log").PromptForSingleSelection()
}
func (a *App) ResizeTerminal(id string, cols, rows int) error {
	return a.terminals.Resize(id, cols, rows)
}
func (a *App) CloseTerminal(id string) error {
	if s, err := a.remoteService(); err == nil {
		return s.Close(id)
	}
	return a.terminals.Close(id)
}

func (a *App) GetZmodemStatus(id string) (zmodem.Status, error) {
	s, err := a.remoteService()
	if err != nil {
		return zmodem.Status{}, err
	}
	p, err := s.Zmodem(id)
	if err != nil {
		return zmodem.Status{}, err
	}
	return p.Status(), nil
}
func (a *App) CancelZmodem(id, requestID string) error {
	s, err := a.remoteService()
	if err != nil {
		return err
	}
	p, err := s.Zmodem(id)
	if err != nil {
		return err
	}
	return p.Cancel(requestID)
}

// The native picker is the only UI entry to grant a transfer access to files.
// A stale picker cannot authorize a later transfer on the same SSH connection.
func (a *App) ChooseZmodemFiles(id, requestID string) error {
	if !a.dialogMu.TryLock() {
		return errors.New("Finish the open file picker first")
	}
	defer a.dialogMu.Unlock()
	s, err := a.remoteService()
	if err != nil {
		return err
	}
	p, err := s.Zmodem(id)
	if err != nil {
		return err
	}
	status := p.Status()
	if status.ID != requestID || status.Phase != "waiting" {
		return errors.New("This ZMODEM request has already finished")
	}
	if a.wails == nil {
		return errors.New("Select files in the desktop app")
	}
	if status.Direction == "upload" {
		paths, err := a.wails.Dialog.OpenFile().SetTitle("ZMODEM · Select files to upload").PromptForMultipleSelection()
		if err != nil {
			return err
		}
		if len(paths) == 0 {
			return p.Cancel(requestID)
		}
		return p.Accept(requestID, paths, "")
	}
	dir, err := a.wails.Dialog.OpenFile().SetTitle("ZMODEM · Select the download folder").CanChooseFiles(false).CanChooseDirectories(true).PromptForSingleSelection()
	if err != nil {
		return err
	}
	if dir == "" {
		return p.Cancel(requestID)
	}
	return p.Accept(requestID, nil, dir)
}

func (a *App) GetAppInfo() AppInfo {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return AppInfo{Name: "Ramos", Version: "0.1.0", Platform: runtime.GOOS + "/" + runtime.GOARCH,
		GoVersion: runtime.Version(), StorageReady: a.store != nil && a.startupErr == nil, ProtocolConnectionsReady: a.remote != nil && a.remoteErr == nil}
}

func (a *App) ListProtocols() []connection.ProtocolInfo { return connection.Protocols() }

func (a *App) ListConnections() ([]connection.Profile, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if err := a.ready(); err != nil {
		return nil, err
	}
	return a.store.List(context.Background())
}

func (a *App) SaveConnection(input connection.Input) (connection.Profile, error) {
	result, err := a.SaveConnectionWithCredential(input, credential.Update{Action: "keep"})
	return result.Profile, err
}

func (a *App) SaveConnectionWithCredential(input connection.Input, update credential.Update) (credential.SaveResult, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.ready(); err != nil {
		return credential.SaveResult{}, err
	}
	if _, err := a.jumpProfiles(input); err != nil {
		return credential.SaveResult{}, err
	}
	return a.credentials.Save(context.Background(), input, update)
}

func (a *App) GetCredentialStatus(input connection.Input) (credential.Status, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if err := a.ready(); err != nil {
		return credential.Status{}, err
	}
	return a.credentials.Status(context.Background(), input)
}

func (a *App) resolveCredential(input connection.Input) (credential.Secret, error) {
	return a.resolveCredentialContext(context.Background(), input)
}
func (a *App) resolveCredentialContext(ctx context.Context, input connection.Input) (credential.Secret, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if err := a.ready(); err != nil {
		return credential.Secret{}, err
	}
	if err := ctx.Err(); err != nil {
		return credential.Secret{}, err
	}
	secret, err := a.credentials.Resolve(ctx, input)
	if ctx.Err() != nil {
		return credential.Secret{}, ctx.Err()
	}
	return secret, err
}

func (a *App) ready() error {
	if a.startupErr != nil {
		return errors.New("The local configuration store cannot be opened; check data directory permissions and disk space")
	}
	if a.store == nil {
		return errors.New("The local configuration store is not ready yet")
	}
	return nil
}

func copyTree(src, dst string) error {
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dst, 0700); err != nil {
		return err
	}
	for _, e := range entries {
		s, d := filepath.Join(src, e.Name()), filepath.Join(dst, e.Name())
		if e.IsDir() {
			if err := copyTree(s, d); err != nil {
				return err
			}
			continue
		}
		in, err := os.Open(s)
		if err != nil {
			return err
		}
		out, err := os.OpenFile(d, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0600)
		if err != nil {
			in.Close()
			return err
		}
		_, err = io.Copy(out, in)
		in.Close()
		out.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

// ListGroups returns persisted empty group paths (Xshell-style folders).
func (a *App) ListGroups() ([]string, error) {
	if a.dataDir == "" {
		return nil, errors.New("The app is not ready")
	}
	b, err := os.ReadFile(filepath.Join(a.dataDir, "groups.json"))
	if os.IsNotExist(err) {
		return []string{}, nil
	}
	if err != nil {
		return nil, err
	}
	var paths []string
	if err := json.Unmarshal(b, &paths); err != nil {
		return nil, err
	}
	return paths, nil
}

// SaveGroups replaces the empty group list; non-empty groups stay derived from sessions.
func (a *App) SaveGroups(paths []string) error {
	if a.dataDir == "" {
		return errors.New("The app is not ready")
	}
	seen := map[string]bool{}
	clean := make([]string, 0, len(paths))
	for _, p := range paths {
		p = strings.TrimSpace(p)
		if p == "" || p == "未分组" || strings.HasPrefix(p, "/") || strings.HasSuffix(p, "/") || strings.Contains(p, "//") {
			return errors.New("Invalid group path")
		}
		for _, part := range strings.Split(p, "/") {
			if strings.TrimSpace(part) == "" {
				return errors.New("Invalid group path")
			}
		}
		if seen[p] {
			continue
		}
		seen[p] = true
		clean = append(clean, p)
	}
	b, err := json.Marshal(clean)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(a.dataDir, "groups.json"), b, 0600)
}
