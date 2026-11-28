package main

import (
	"fmt"
	"path/filepath"

	"sheetsmith/internal/applog"
	"sheetsmith/internal/editor"
	"sheetsmith/internal/recent"
)

// Recent files (File › Open Recent). The UI records a file whenever the
// open document's file changes (open, save as, ...), see
// frontend/src/lib/recent.svelte.ts.

// RecentFiles lists recently used projects, most recent first. Files that
// no longer exist are dropped.
func (a *App) RecentFiles() []recent.Entry {
	files, err := recent.Files()
	if err != nil {
		applog.Warnf("recent: %v", err)
	}
	return files
}

// AddRecent records that a project was opened or saved and returns the list.
func (a *App) AddRecent(path string) []recent.Entry {
	files, err := recent.Add(path)
	if err != nil {
		applog.Warnf("recent: %v", err)
	}
	return files
}

// ClearRecent empties the list.
func (a *App) ClearRecent() []recent.Entry {
	files, err := recent.Clear()
	if err != nil {
		applog.Warnf("recent: %v", err)
	}
	applog.Infof("recent: cleared")
	return files
}

// OpenRecent opens a project from the recent list. A file that has been
// moved or deleted is removed from the list.
func (a *App) OpenRecent(path string) (editor.View, error) {
	if !recent.FileExists(path) {
		recent.Remove(path)
		applog.Warnf("recent: %s no longer exists", path)
		return a.ed.State(), fmt.Errorf("%s was moved or deleted, so it was removed from Open Recent", filepath.Base(path))
	}
	v, err := a.ed.Open(path)
	if err != nil {
		applog.Errorf("open: %s: %v", path, err)
		return v, err
	}
	applog.Infof("open: %s (recent)", path)
	return v, nil
}
