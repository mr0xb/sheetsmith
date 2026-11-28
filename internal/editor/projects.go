package editor

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"sheetsmith/internal/document"
	"sheetsmith/internal/formats"
	"sheetsmith/internal/userdata"
)

// Project files: plain projects and bundles (see document/bundle.go), and
// relinking images that have moved.

// BundleCacheDir is where images from opened bundles are extracted:
// "bundles" in the user's config folder. Files there are named by content
// hash and shared between bundles; deleting the folder while the app is
// closed is safe, since bundles are extracted again when opened.
func BundleCacheDir() string {
	d, err := userdata.Dir()
	if err != nil {
		return filepath.Join(os.TempDir(), "sheetsmith-bundles")
	}
	return filepath.Join(d, "bundles")
}

func openDocument(path string) (*document.Document, bool, error) {
	return document.Open(path, BundleCacheDir())
}

// writeLocked saves the document in the open file's format. A project
// opened from a bundle stays a bundle, and so does a bundle file being
// overwritten, so a plain save never replaces images the user had packed.
// Plain projects also record image paths relative to the project.
func (e *Editor) writeLocked(path string) error {
	if e.bundle || document.IsBundle(path) {
		if err := e.doc.SaveBundle(path); err != nil {
			return err
		}
		e.bundle = true
		return nil
	}
	c := e.doc.Clone()
	c.SetRelativeSources(filepath.Dir(path))
	return c.Save(path)
}

// SaveBundle saves the project and copies of all its images as one file.
// The open file becomes that bundle, so later saves update it.
func (e *Editor) SaveBundle(path string) (View, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if path == "" {
		return e.viewLocked(), errors.New("no file name")
	}
	if filepath.Ext(path) == "" {
		path += "." + document.FileExtension
	}
	if err := e.doc.SaveBundle(path); err != nil {
		return e.viewLocked(), err
	}
	e.path, e.dirty, e.bundle = path, false, true
	return e.viewLocked(), nil
}

// MissingSource is an image the project uses that isn't on disk.
type MissingSource struct {
	Source string `json:"source"` // the path the project has for it
	Name   string `json:"name"`   // its file name
	// Stickers lists the names of the stickers that use it.
	Stickers []string `json:"stickers"`
}

// RelinkResult reports a relink.
type RelinkResult struct {
	View View `json:"view"`
	// Relinked counts the images pointed at a new file: the one picked
	// plus any others found by name in the same folder.
	Relinked int `json:"relinked"`
	// Missing lists the images still missing afterwards.
	Missing []MissingSource `json:"missing"`
}

// MissingSources lists the images that can't be found, in sticker order.
func (e *Editor) MissingSources() []MissingSource {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.missingLocked()
}

func (e *Editor) missingLocked() []MissingSource {
	out := []MissingSource{}
	index := map[string]int{}
	for _, s := range e.doc.Stickers {
		if s.Source == "" {
			continue
		}
		if i, ok := index[s.Source]; ok {
			if i >= 0 {
				out[i].Stickers = append(out[i].Stickers, s.Name)
			}
			continue
		}
		if fileExists(s.Source) {
			index[s.Source] = -1 // present; never listed
			continue
		}
		index[s.Source] = len(out)
		out = append(out, MissingSource{Source: s.Source, Name: filepath.Base(s.Source), Stickers: []string{s.Name}})
	}
	return out
}

// Relink points every sticker using the image at oldSource to newPath.
// Other missing images whose file name (ignoring case) is in newPath's
// folder are relinked too, since moved images usually moved together. It
// is one undoable change.
func (e *Editor) Relink(oldSource, newPath string) (RelinkResult, error) {
	fi, err := os.Stat(newPath)
	if err != nil || fi.IsDir() {
		return RelinkResult{View: e.State(), Missing: e.MissingSources()}, fmt.Errorf("%s isn't a file", filepath.Base(newPath))
	}
	if !formats.Supported(newPath) {
		return RelinkResult{View: e.State(), Missing: e.MissingSources()}, fmt.Errorf("%s isn't a supported image", filepath.Base(newPath))
	}
	if abs, err := filepath.Abs(newPath); err == nil {
		newPath = abs
	}
	relinked := 0
	view, err := e.mutate(Change{}, func(d *document.Document) error {
		moves := map[string]string{oldSource: newPath}
		folder := folderIndex(filepath.Dir(newPath))
		for _, s := range d.Stickers {
			if s.Source == "" || s.Source == oldSource {
				continue
			}
			if _, seen := moves[s.Source]; seen || fileExists(s.Source) {
				continue
			}
			if p, ok := folder[strings.ToLower(filepath.Base(s.Source))]; ok {
				moves[s.Source] = p
			}
		}
		used := false
		for _, s := range d.Stickers {
			if p, ok := moves[s.Source]; ok && s.Source != "" {
				s.Source, s.RelSource = p, ""
				used = true
			}
		}
		if !used {
			return fmt.Errorf("no sticker uses %s", filepath.Base(oldSource))
		}
		relinked = len(moves)
		for _, p := range moves {
			e.sources.get(p) // begin decoding now
		}
		return nil
	})
	if err != nil {
		return RelinkResult{View: view, Missing: e.MissingSources()}, err
	}
	return RelinkResult{View: view, Relinked: relinked, Missing: e.MissingSources()}, nil
}

// folderIndex maps lower-cased file names in dir to their paths.
func folderIndex(dir string) map[string]string {
	out := map[string]string{}
	entries, _ := os.ReadDir(dir)
	for _, en := range entries {
		if !en.IsDir() {
			out[strings.ToLower(en.Name())] = filepath.Join(dir, en.Name())
		}
	}
	return out
}

func fileExists(path string) bool {
	fi, err := os.Stat(path)
	return err == nil && !fi.IsDir()
}
