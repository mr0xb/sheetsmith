package document

import (
	"os"
	"path/filepath"
	"strings"
)

// Projects reference images by absolute path, which breaks when a folder
// is moved or renamed, or the project is copied to another computer. Each
// sticker therefore also records its image's path relative to the project
// file (RelSource), and loading falls back to it when the absolute path is
// gone. Moving the project together with its images (e.g. a folder holding
// both) keeps it working.

// SetRelativeSources records each image's path relative to dir, the folder
// the project is being saved in. Images on another drive (Windows) or with
// no path get no relative path.
func (d *Document) SetRelativeSources(dir string) {
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return
	}
	for _, s := range d.Stickers {
		s.RelSource = ""
		if s.Source == "" || !filepath.IsAbs(s.Source) {
			continue
		}
		if rel, err := filepath.Rel(absDir, s.Source); err == nil {
			s.RelSource = filepath.ToSlash(rel)
		}
	}
}

// ResolveSources points stickers whose image is missing at the copy found
// through their relative path, if there is one. dir is the project file's
// folder. It returns how many stickers were redirected.
func (d *Document) ResolveSources(dir string) int {
	n := 0
	for _, s := range d.Stickers {
		if s.Source != "" && exists(s.Source) {
			continue
		}
		p, ok := relativeTo(dir, s.RelSource)
		if !ok || !exists(p) {
			continue
		}
		s.Source = p
		n++
	}
	return n
}

// relativeTo joins a slash-separated relative path onto dir.
func relativeTo(dir, rel string) (string, bool) {
	if rel == "" || strings.HasPrefix(rel, "/") || filepath.IsAbs(rel) {
		return "", false
	}
	p, err := filepath.Abs(filepath.Join(dir, filepath.FromSlash(rel)))
	return p, err == nil
}

// exists reports whether path is an existing regular file.
func exists(path string) bool {
	fi, err := os.Stat(path)
	return err == nil && !fi.IsDir()
}
