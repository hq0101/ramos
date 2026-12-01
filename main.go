package main

import (
	"embed"
	"log"
	"net/http"
	"os"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

//go:embed all:frontend/dist
var assets embed.FS

//go:embed build/appicon.png
var appIcon []byte

func main() {
	deck := NewApp()
	fileServer := application.AssetFileServerFS(assets)
	opts := application.Options{
		Name:        "Ramos",
		Description: "Cross-platform remote connection workspace",
		Services:    []application.Service{application.NewService(deck)},
		Assets: application.AssetOptions{
			Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if strings.HasPrefix(r.URL.Path, "/desktop-frame/") {
					deck.assets().ServeHTTP(w, r)
					return
				}
				fileServer.ServeHTTP(w, r)
			}),
		},
	}
	// Native UI acceptance and debugging hook, e.g. --remote-debugging-port=9222.
	if args := os.Getenv("RAMOS_WEBVIEW_ARGS"); args != "" {
		opts.Windows = application.WindowsOptions{AdditionalBrowserArgs: strings.Fields(args)}
	}
	// Separate WebView2 profile so test instances can run beside a live session.
	if dir := os.Getenv("RAMOS_WEBVIEW_DATA_DIR"); dir != "" {
		opts.Windows.WebviewUserDataPath = dir
	}
	app := application.New(opts)
	deck.attach(app)
	app.SetIcon(appIcon)
	window := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title: "Ramos", Width: 1280, Height: 820,
		MinWidth: 1000, MinHeight: 640,
		BackgroundColour: application.NewRGBA(16, 21, 25, 255),
	})
	window.RegisterHook(events.Common.WindowClosing, func(event *application.WindowEvent) {
		if deck.confirmQuit() {
			event.Cancel()
		}
	})
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}