package main

import (
	"context"
	"github.com/cockroachdb/errors"
	"time"
	"unicode/utf8"
)

// Clipboard changes require an explicit action on a particular desktop tab.
func (a *App) DesktopClipboard(id, action string) (string, error) {
	s, err := a.remoteService()
	if err != nil {
		return "", err
	}
	text := ""
	if action == "publish" {
		var ok bool
		text, ok = a.wails.Clipboard.Text()
		if !ok {
			return "", errors.New("Cannot read the local text clipboard")
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return s.Clipboard(ctx, id, action, text)
}
func (a *App) SetLocalClipboard(text string) error {
	if len(text) > 512<<10 || !utf8.ValidString(text) {
		return errors.New("Clipboard text is invalid or too large")
	}
	if !a.wails.Clipboard.SetText(text) {
		return errors.New("Cannot write to the local clipboard")
	}
	return nil
}
