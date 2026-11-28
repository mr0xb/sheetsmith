package recent

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func paths(l List) []string {
	out := []string{}
	for _, e := range l.Files {
		out = append(out, filepath.Base(e.Path))
	}
	return out
}

func TestAddOrdersDedupesAndCaps(t *testing.T) {
	dir := t.TempDir()
	var l List
	now := time.Now()
	for i := 0; i < 12; i++ {
		l.Add(filepath.Join(dir, fmt.Sprintf("p%d.sheetsmith", i)), now)
	}
	if len(l.Files) != Max || filepath.Base(l.Files[0].Path) != "p11.sheetsmith" || filepath.Base(l.Files[9].Path) != "p2.sheetsmith" {
		t.Fatalf("list = %v", paths(l))
	}
	// Re-adding moves to the top without a duplicate; a relative or
	// unclean path is the same file.
	l.Add(filepath.Join(dir, "sub", "..", "p5.sheetsmith"), now)
	if got := paths(l); len(got) != Max || got[0] != "p5.sheetsmith" || got[1] != "p11.sheetsmith" {
		t.Fatalf("after re-add: %v", got)
	}
	n := 0
	for _, e := range l.Files {
		if filepath.Base(e.Path) == "p5.sheetsmith" {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("p5 listed %d times", n)
	}
	e := l.Files[0]
	if e.Name != "p5" || e.Dir != dir || !filepath.IsAbs(e.Path) {
		t.Fatalf("entry = %+v", e)
	}
	l.Add("", now)
	if len(l.Files) != Max || l.Files[0].Name != "p5" {
		t.Fatal("empty path was added")
	}
}

func TestRemoveAndPrune(t *testing.T) {
	dir := t.TempDir()
	var l List
	for _, n := range []string{"a", "b", "c"} {
		l.Add(filepath.Join(dir, n+".sheetsmith"), time.Now())
	}
	if !l.Remove(filepath.Join(dir, "b.sheetsmith")) || l.Remove(filepath.Join(dir, "zzz.sheetsmith")) {
		t.Fatal("Remove result")
	}
	// Duplicates and missing files (e.g. from a hand-edited file) go.
	l.Files = append(l.Files, l.Files[0])
	changed := l.Prune(func(p string) bool { return filepath.Base(p) != "a.sheetsmith" })
	if got := paths(l); !changed || len(got) != 1 || got[0] != "c.sheetsmith" {
		t.Fatalf("after prune: %v (changed %v)", got, changed)
	}
	if l.Prune(func(string) bool { return true }) {
		t.Fatal("nothing to prune, but changed")
	}
}

func TestStoredList(t *testing.T) {
	cfg := t.TempDir()
	t.Setenv("SHEETSMITH_CONFIG_DIR", cfg)
	dir := t.TempDir()
	a := filepath.Join(dir, "a.sheetsmith")
	b := filepath.Join(dir, "b.sheetsmith")
	os.WriteFile(a, []byte("{}"), 0o644)
	os.WriteFile(b, []byte("{}"), 0o644)

	if files, err := Files(); err != nil || len(files) != 0 {
		t.Fatalf("empty: %v %v", files, err)
	}
	Add(a)
	files, err := Add(b)
	if err != nil || len(files) != 2 || files[0].Path != b {
		t.Fatalf("after adds: %+v %v", files, err)
	}
	if _, err := os.Stat(filepath.Join(cfg, "recent.json")); err != nil {
		t.Fatal("recent.json not written")
	}
	// A deleted file disappears from the list (and from recent.json).
	os.Remove(b)
	if files, _ := Files(); len(files) != 1 || files[0].Path != a {
		t.Fatalf("after delete: %+v", files)
	}
	if files, _ := Remove(a); len(files) != 0 {
		t.Fatalf("after remove: %+v", files)
	}
	Add(a)
	if files, _ := Clear(); len(files) != 0 {
		t.Fatalf("after clear: %+v", files)
	}
	if files, _ := Files(); len(files) != 0 {
		t.Fatalf("clear not saved: %+v", files)
	}
}

func TestStoredListSurvivesBadFile(t *testing.T) {
	cfg := t.TempDir()
	t.Setenv("SHEETSMITH_CONFIG_DIR", cfg)
	os.WriteFile(filepath.Join(cfg, "recent.json"), []byte("{not json"), 0o644)
	files, err := Files()
	if err == nil || len(files) != 0 {
		t.Fatalf("files=%v err=%v", files, err)
	}
	a := filepath.Join(t.TempDir(), "a.sheetsmith")
	os.WriteFile(a, []byte("{}"), 0o644)
	if files, err := Add(a); err != nil || len(files) != 1 {
		t.Fatalf("add after bad file: %v %v", files, err)
	}
}
