//go:build !browserdev

package main

import (
	"log"
	"net/http"
	"strings"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/linux"
	"github.com/wailsapp/wails/v2/pkg/options/mac"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
)

func main() {
	app := NewApp()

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
		OnStartup:     app.startup,
		OnBeforeClose: app.beforeClose,
		Bind:          []interface{}{app},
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
