//go:build browserdev

package main

import (
	"sheetsmith/internal/editor"
	"sheetsmith/internal/params"
)

// Path-based variants of dialog-driven methods, for browser dev mode and
// automated UI checks (there are no native file dialogs in the browser).

// ExportPath exports to the given file instead of asking for one.
func (a *App) ExportPath(path, exporterID string, v params.Values) (editor.ExportResult, error) {
	return a.exportTo(path, exporterID, v)
}
