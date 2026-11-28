package main

import (
	"path/filepath"
	"strings"

	"sheetsmith/internal/applog"
	"sheetsmith/internal/document"
)

// openArgs opens a project named on the command line, which is how file
// managers launch the app for a .sheetsmith file (the desktop entry runs
// `sheetsmith %f`). It runs before the window opens, so the UI's first
// State() call already shows the project. Other arguments are ignored.
func (a *App) openArgs(args []string) {
	for _, arg := range args {
		if strings.HasPrefix(arg, "-") || !strings.EqualFold(filepath.Ext(arg), "."+document.FileExtension) {
			continue
		}
		if _, err := a.ed.Open(arg); err != nil {
			applog.Errorf("open %s: %v", arg, err)
		} else {
			applog.Infof("Opened %s from the command line", arg)
		}
		return
	}
}
