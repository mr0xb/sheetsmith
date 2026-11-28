// Package recent keeps the list of recently opened and saved projects
// (File › Open Recent) in recent.json in the user's config folder.
package recent

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"sheetsmith/internal/userdata"
)

// Max is how many files the list keeps.
const Max = 10

// Entry is one recent project.
type Entry struct {
	Path string `json:"path"`
	// Name is the file name without its extension, for menus.
	Name string `json:"name"`
	// Dir is the folder holding the file.
	Dir    string    `json:"dir"`
	UsedAt time.Time `json:"usedAt"`
}

// List is the recent files, most recent first.
type List struct {
	Files []Entry `json:"files"`
}

// Add puts path at the top of the list, removing an older entry for the
// same file, and drops the oldest entries beyond Max.
func (l *List) Add(path string, now time.Time) {
	path = clean(path)
	if path == "" {
		return
	}
	l.Remove(path)
	e := Entry{Path: path, Name: strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)), Dir: filepath.Dir(path), UsedAt: now}
	l.Files = append([]Entry{e}, l.Files...)
	if len(l.Files) > Max {
		l.Files = l.Files[:Max]
	}
}

// Remove drops path from the list. It reports whether it was there.
func (l *List) Remove(path string) bool {
	path = clean(path)
	kept := l.Files[:0]
	removed := false
	for _, e := range l.Files {
		if same(e.Path, path) {
			removed = true
			continue
		}
		kept = append(kept, e)
	}
	l.Files = kept
	return removed
}

// Prune drops entries whose file no longer exists, duplicates and entries
// beyond Max (from a hand-edited file). It reports whether anything changed.
func (l *List) Prune(exists func(path string) bool) bool {
	kept := make([]Entry, 0, len(l.Files))
	seen := map[string]bool{}
	for _, e := range l.Files {
		key := key(e.Path)
		if e.Path == "" || seen[key] || !exists(e.Path) || len(kept) == Max {
			continue
		}
		seen[key] = true
		kept = append(kept, e)
	}
	changed := len(kept) != len(l.Files)
	l.Files = kept
	return changed
}

func clean(path string) string {
	if path == "" {
		return ""
	}
	if abs, err := filepath.Abs(path); err == nil {
		return abs
	}
	return filepath.Clean(path)
}

// key compares paths the way the OS does: case-insensitively on Windows
// and macOS (their default file systems), exactly elsewhere.
func key(path string) string {
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		return strings.ToLower(path)
	}
	return path
}

func same(a, b string) bool { return key(a) == key(b) }

// FileExists reports whether path is an existing regular file.
func FileExists(path string) bool {
	fi, err := os.Stat(path)
	return err == nil && !fi.IsDir()
}

// ---- Stored list ----

const fileName = "recent" // recent.json

var mu sync.Mutex

// update loads the stored list, applies fn, prunes missing files and saves
// the list if anything changed.
func update(fn func(l *List) bool) ([]Entry, error) {
	mu.Lock()
	defer mu.Unlock()
	var l List
	loadErr := userdata.LoadOrSetAside(fileName, &l)
	changed := fn(&l)
	if l.Prune(FileExists) {
		changed = true
	}
	if l.Files == nil {
		l.Files = []Entry{}
	}
	if changed {
		if err := userdata.Save(fileName, l); err != nil {
			return l.Files, err
		}
	}
	return l.Files, loadErr
}

// Files returns the stored list, without files that no longer exist.
func Files() ([]Entry, error) {
	return update(func(*List) bool { return false })
}

// Add records that path was opened or saved.
func Add(path string) ([]Entry, error) {
	return update(func(l *List) bool { l.Add(path, time.Now()); return true })
}

// Remove drops path from the stored list.
func Remove(path string) ([]Entry, error) {
	return update(func(l *List) bool { return l.Remove(path) })
}

// Clear empties the stored list.
func Clear() ([]Entry, error) {
	return update(func(l *List) bool { l.Files = nil; return true })
}
