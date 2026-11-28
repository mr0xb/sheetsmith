package main

import (
	"errors"
	"path/filepath"
	"strings"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"sheetsmith/internal/applog"
	"sheetsmith/internal/document"
	"sheetsmith/internal/editor"
	"sheetsmith/internal/formats"
)

// Bundles (a project with copies of its images in one file) and relinking
// images that have moved. The *File / *Path variants take a path instead
// of showing a dialog, for browser dev mode and scripted tests.

// SaveBundleAs asks for a file name and saves the project together with
// copies of all its images, so it can be moved or sent as one file.
func (a *App) SaveBundleAs() (editor.View, error) {
	if a.ctx == nil {
		return a.ed.State(), errors.New("SaveBundleAs needs a native dialog, which is unavailable in browser mode")
	}
	cur := a.ed.State().FilePath
	path, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:           "Save as bundle (project + images)",
		DefaultFilename: nameOr(cur, "Untitled") + "." + document.FileExtension,
		Filters:         projectFilter,
	})
	if err != nil || path == "" {
		return a.ed.State(), err
	}
	return a.SaveBundleFile(path)
}

// SaveBundleFile saves a bundle to path without a dialog.
func (a *App) SaveBundleFile(path string) (editor.View, error) {
	v, err := a.ed.SaveBundle(path)
	if err != nil {
		applog.Errorf("bundle: saving %s failed: %v", path, err)
		return v, err
	}
	applog.Infof("bundle: saved %s with %d sticker(s)", v.FilePath, len(v.Stickers))
	return v, nil
}

// OpenProjectFile opens a project or bundle without a dialog.
func (a *App) OpenProjectFile(path string) (editor.View, error) {
	v, err := a.ed.Open(path)
	if err != nil {
		applog.Errorf("open: %s: %v", path, err)
		return v, err
	}
	if missing := a.ed.MissingSources(); len(missing) > 0 {
		applog.Warnf("open: %s: %d image(s) not found", filepath.Base(path), len(missing))
	}
	return v, nil
}

// MissingSources lists the images the open project can't find.
func (a *App) MissingSources() []editor.MissingSource { return a.ed.MissingSources() }

// RelinkDialog asks where a missing image is now and points the stickers
// using it there. Other missing images found in the same folder are
// relinked too. Cancelling changes nothing.
func (a *App) RelinkDialog(source string) (editor.RelinkResult, error) {
	if a.ctx == nil {
		return editor.RelinkResult{View: a.ed.State(), Missing: a.ed.MissingSources()},
			errors.New("RelinkDialog needs a native dialog, which is unavailable in browser mode")
	}
	exts := formats.Extensions()
	pats := make([]string, len(exts))
	for i, e := range exts {
		pats[i] = "*." + e
	}
	opts := runtime.OpenDialogOptions{
		Title:   "Locate " + filepath.Base(source),
		Filters: []runtime.FileFilter{{DisplayName: "Images", Pattern: strings.Join(pats, ";")}},
	}
	if p := a.ed.State().FilePath; p != "" {
		opts.DefaultDirectory = filepath.Dir(p)
	}
	path, err := runtime.OpenFileDialog(a.ctx, opts)
	if err != nil || path == "" {
		return editor.RelinkResult{View: a.ed.State(), Missing: a.ed.MissingSources()}, err
	}
	return a.RelinkPath(source, path)
}

// RelinkPath relinks a missing image to path without a dialog.
func (a *App) RelinkPath(source, path string) (editor.RelinkResult, error) {
	res, err := a.ed.Relink(source, path)
	if err != nil {
		applog.Warnf("relink: %s -> %s: %v", source, path, err)
		return res, err
	}
	applog.Infof("relink: %s -> %s (%d image(s) relinked, %d still missing)", filepath.Base(source), path, res.Relinked, len(res.Missing))
	return res, nil
}
