package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/cockroachdb/errors"
	"golang.org/x/crypto/ssh"
	"ramos/internal/apperror"
)

type PrivateKeyFile struct {
	Name      string `json:"name"`
	Content   string `json:"content"`
	Encrypted bool   `json:"encrypted"`
}

// The native picker is the only bridge entry for reading a private key file.
func (a *App) ChoosePrivateKey() (*PrivateKeyFile, error) {
	if !a.dialogMu.TryLock() {
		return nil, errors.New("Finish the open file picker first")
	}
	if a.wails == nil {
		a.dialogMu.Unlock()
		return nil, errors.New("Select the private key in the desktop app")
	}
	defer a.dialogMu.Unlock()
	file, err := a.wails.Dialog.OpenFile().SetTitle("Select an SSH private key").AddFilter("All files (including id_ed25519 / id_rsa)", "*").PromptForSingleSelection()
	if err != nil {
		return nil, errors.New("Cannot open the private key file picker")
	}
	if file == "" {
		return nil, nil
	}
	return readPrivateKeyFile(file)
}

func readPrivateKeyFile(file string) (*PrivateKeyFile, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, errors.New("Cannot read the private key file; check access permissions")
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return nil, errors.New("Select a regular private key file")
	}
	const limit = 1 << 20
	if info.Size() > limit {
		return nil, errors.New("The private key file must not exceed 1 MiB")
	}
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, errors.New("Reading the private key file failed")
	}
	if len(data) > limit {
		return nil, errors.New("The private key file must not exceed 1 MiB")
	}
	if strings.HasPrefix(string(data), "PuTTY-User-Key-File-") {
		return nil, errors.New("PPK is not supported yet; export it as an OpenSSH private key first")
	}
	_, err = ssh.ParseRawPrivateKey(data)
	var encrypted *ssh.PassphraseMissingError
	needsPassphrase := errors.As(err, &encrypted)
	if err != nil && !needsPassphrase {
		return nil, apperror.New("key_invalid", "The file is not a valid OpenSSH / PEM private key; do not select a .pub public key file")
	}
	return &PrivateKeyFile{Name: filepath.Base(file), Content: string(data), Encrypted: needsPassphrase}, nil
}
