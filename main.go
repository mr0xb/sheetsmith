//go:build !browserdev

package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"strings"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/linux"
	"github.com/wailsapp/wails/v2/pkg/options/mac"
	"github.com/wailsapp/wails/v2/pkg/options/windows"

	"sheetsmith/internal/applog"
)

func main() {
	app := NewApp()
	app.openArgs(os.Args[1:]) // `sheetsmith file.sheetsmith`, e.g. from a file manager

	err := wails.Run(&options.App{
		Title:     "Sheetsmith",
		Width:     1440,
		Height:    900,
		MinWidth:  960,
		MinHeight: 600,
		// Frameless: the UI draws its own title bar (frontend/src/components/TitleBar.svelte).
		// Elements with CSS `--wails-draggable: drag` move the window.
		Frameless: true,
		AssetServer: &assetserver.Options{
			Assets: assets,
			// /preview/* images are rendered by Go. Middleware (not Handler)
			// so they take priority over the Vite dev server's SPA fallback.
			Middleware: func(next http.Handler) http.Handler {
				preview, cut := app.previewHandler(), app.cutHandler()
				return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if strings.HasPrefix(r.URL.Path, "/preview/") {
						preview.ServeHTTP(w, r)
						return
					}
					if strings.HasPrefix(r.URL.Path, "/cut/") {
						cut.ServeHTTP(w, r)
						return
					}
					next.ServeHTTP(w, r)
				})
			},
		},
		BackgroundColour: &options.RGBA{R: 30, G: 30, B: 30, A: 255},
		DragAndDrop: &options.DragAndDrop{
			EnableFileDrop:     true, // OS file drops arrive as paths via OnFileDrop
			DisableWebViewDrop: true,
		},
		Logger:        wailsLogger{}, // into the debug console (and stderr)
		OnStartup:     app.startup,
		OnBeforeClose: app.beforeClose,
		OnShutdown: func(context.Context) {
			app.stopAutosave() // normal quit: drop the autosave
			app.stopMCP()
		},
		Bind: []interface{}{app},
		Linux: &linux.Options{
			Icon:             icon,
			ProgramName:      "sheetsmith",
			WebviewGpuPolicy: linux.WebviewGpuPolicyOnDemand,
		},
		Windows: &windows.Options{Theme: windows.SystemDefault},
		Mac: &mac.Options{
			TitleBar: mac.TitleBarHiddenInset(),
			About:    &mac.AboutInfo{Title: "Sheetsmith", Message: "Sticker & print sheet designer"},
		},
	})
	if err != nil {
		log.Fatal(err)
	}
}

// wailsLogger sends the framework's own log messages to the app log, so they
// appear in the debug console. Wails filters by LogLevel before calling it.
type wailsLogger struct{}

func (wailsLogger) Print(m string)   { applog.Default.Add(applog.Info, "wails", m) }
func (wailsLogger) Trace(m string)   { applog.Default.Add(applog.Debug, "wails", m) }
func (wailsLogger) Debug(m string)   { applog.Default.Add(applog.Debug, "wails", m) }
func (wailsLogger) Info(m string)    { applog.Default.Add(applog.Info, "wails", m) }
func (wailsLogger) Warning(m string) { applog.Default.Add(applog.Warn, "wails", m) }
func (wailsLogger) Error(m string)   { applog.Default.Add(applog.Error, "wails", m) }
func (wailsLogger) Fatal(m string) {
	applog.Default.Add(applog.Error, "wails", m)
	os.Exit(1)
}
