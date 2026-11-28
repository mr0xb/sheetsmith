package editor

import "sheetsmith/internal/document"

// Snapshot returns a copy of the document with its file path and whether it
// has unsaved changes (for autosave).
func (e *Editor) Snapshot() (doc *document.Document, path string, dirty bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.doc.Clone(), e.path, e.dirty
}

// Restore replaces the document with recovered work (an autosave). It keeps
// the project's file path, if it had one, and is marked as unsaved so the
// user saves it; undo history starts empty.
func (e *Editor) Restore(d *document.Document, path string) View {
	d.Normalize()
	e.mu.Lock()
	defer e.mu.Unlock()
	e.doc, e.path, e.dirty = d, path, true
	e.undo, e.redo, e.lastKey = nil, nil, ""
	syncItems(d)
	for _, s := range d.Stickers {
		if s.Source != "" {
			e.sources.get(s.Source) // start loading in the background
		}
	}
	return e.viewLocked()
}
