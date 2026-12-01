package main

import (
	"context"
	"github.com/cockroachdb/errors"
	"ramos/internal/remote"
)

// confirmQuit reports whether closing the window should be prevented.
func (a *App) confirmQuit() bool {
	if !a.terminals.HasActive() && (a.remote == nil || !a.remote.HasActive()) {
		return false
	}
	if !a.dialogMu.TryLock() {
		return true
	}
	defer a.dialogMu.Unlock()
	if a.wails == nil {
		return false
	}
	answer := make(chan string, 1)
	dialog := a.wails.Dialog.Question().SetTitle("Quit Ramos").SetMessage("There are still active connections or connection requests. Quitting will close all sessions and interrupt running commands and file transfers. Quit anyway?")
	dialog.AddButton("Yes").OnClick(func() { answer <- "Yes" })
	no := dialog.AddButton("No").OnClick(func() { answer <- "No" })
	dialog.SetDefaultButton(no).SetCancelButton(no)
	dialog.Show()
	return <-answer != "Yes"
}
func (a *App) DeleteConnection(id string) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.ready(); err != nil {
		return "", err
	}
	return a.credentials.Delete(context.Background(), id)
}
func (a *App) OpenSessionFiles(id string) error {
	s, e := a.remoteService()
	if e != nil {
		return e
	}
	return s.OpenSessionFiles(id)
}
func (a *App) GetFileStatus(id string) (remote.FileStatus, error) {
	s, e := a.remoteService()
	if e != nil {
		return remote.FileStatus{}, e
	}
	return s.FileStatus(id)
}
func (a *App) FileOperation(id, side, action, dir, name, target string) error {
	if side == "local" {
		return remote.LocalFileOperation(action, dir, name, target)
	}
	if side != "remote" {
		return errors.New("Invalid file operation side")
	}
	s, e := a.remoteService()
	if e != nil {
		return e
	}
	return s.FileOperation(id, action, dir, name, target)
}

func (a *App) RetryFileTransfer(id, jobID string) (remote.Transfer, error) {
	s, err := a.remoteService()
	if err != nil {
		return remote.Transfer{}, err
	}
	return s.RetryTransfer(id, jobID)
}
