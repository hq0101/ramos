// Package preference defines non-secret application-wide display preferences.
package preference

import (
	"math"

	"github.com/cockroachdb/errors"
)

type Values struct {
	Version               int     `json:"version"`
	Theme                 string  `json:"theme"`
	Language              string  `json:"language"`
	FontFamily            string  `json:"fontFamily"`
	FontSize              int     `json:"fontSize"`
	LineHeight            float64 `json:"lineHeight"`
	Scrollback            int     `json:"scrollback"`
	CursorStyle           string  `json:"cursorStyle"`
	CursorBlink           bool    `json:"cursorBlink"`
	RightClickPaste       bool    `json:"rightClickPaste"`
	CopyOnSelect          bool    `json:"copyOnSelect"`
	ConfirmMultilinePaste bool    `json:"confirmMultilinePaste"`
	URLLinks              bool    `json:"urlLinks"`
	DesktopKeys           string  `json:"desktopKeys"`
	DesktopResolution     string  `json:"desktopResolution"`
	VNCAutoClipboard      bool    `json:"vncAutoClipboard"`
	RDPAutoClipboard      bool    `json:"rdpAutoClipboard"`
	VNCCompression        int     `json:"vncCompression"`
	VNCQuality            int     `json:"vncQuality"`
	VNCLocalCursor        bool    `json:"vncLocalCursor"`
}

type Snapshot struct {
	Revision int64  `json:"revision"`
	Values   Values `json:"values"`
}

func Defaults() Values {
	return Values{Version: 1, Theme: "dark", Language: "system", FontFamily: "cascadia", FontSize: 13, LineHeight: 1.35, Scrollback: 5000, CursorStyle: "block", CursorBlink: true, ConfirmMultilinePaste: true, URLLinks: true, DesktopKeys: "fullscreen", DesktopResolution: "session", VNCAutoClipboard: true, RDPAutoClipboard: true, VNCCompression: 2, VNCQuality: 8, VNCLocalCursor: true}
}

func (v Values) Validate() error {
	switch v.DesktopKeys {
	case "local", "remote", "fullscreen":
	default:
		return errors.New("Select a valid Windows key combination policy")
	}
	if v.VNCCompression < 0 || v.VNCCompression > 9 {
		return errors.New("VNC compression level must be between 0 and 9")
	}
	if v.VNCQuality < 0 || v.VNCQuality > 9 {
		return errors.New("VNC quality level must be between 0 and 9")
	}
	switch v.DesktopResolution {
	case "session", "window", "screen":
	default:
		return errors.New("Select a valid connect resolution source")
	}

	if v.Version != 1 {
		return errors.New("Unsupported preferences version; use a matching client")
	}
	switch v.Theme {
	case "dark", "light", "system":
	default:
		return errors.New("Select a valid theme")
	}
	switch v.Language {
	case "system", "zh-CN", "zh-TW", "en":
	default:
		return errors.New("Select a valid language")
	}
	switch v.FontFamily {
	case "system", "cascadia", "consolas", "jetbrains", "menlo", "dejavu":
	default:
		return errors.New("Select a valid terminal font")
	}
	if v.FontSize < 10 || v.FontSize > 28 {
		return errors.New("Terminal font size must be between 10 and 28")
	}
	if math.IsNaN(v.LineHeight) || math.IsInf(v.LineHeight, 0) || v.LineHeight < 1 || v.LineHeight > 2 {
		return errors.New("Terminal line height must be between 1.0 and 2.0")
	}
	if v.Scrollback < 500 || v.Scrollback > 50000 {
		return errors.New("Scrollback must be between 500 and 50000 lines")
	}
	switch v.CursorStyle {
	case "block", "bar", "underline":
	default:
		return errors.New("Select a valid cursor style")
	}
	return nil
}
