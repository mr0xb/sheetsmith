package main

import (
	"sheetsmith/internal/applog"
	"sheetsmith/internal/editor"
)

// Mail merge. The data file is picked with PickFile (or typed as a path,
// which also works in browser dev mode).

// PreviewMerge reads the data file and reports what a merge would create.
func (a *App) PreviewMerge(req editor.MergeRequest) (editor.MergePreview, error) {
	return a.ed.PreviewMerge(req)
}

// Merge creates one label per data row from the template.
func (a *App) Merge(req editor.MergeRequest) (editor.MergeResult, error) {
	res, err := a.ed.Merge(req)
	if err != nil {
		applog.Warnf("merge: %v", err)
	} else {
		applog.Infof("merge: %d label(s) from %s", res.Labels, req.Path)
	}
	return res, err
}

// Remerge regenerates a template's labels from its saved merge settings.
func (a *App) Remerge(id string) (editor.MergeResult, error) {
	res, err := a.ed.Remerge(id)
	if err == nil {
		applog.Infof("merge: updated %d label(s)", res.Labels)
	}
	return res, err
}
