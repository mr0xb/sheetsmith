package editor

import (
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"sheetsmith/internal/document"
)

func TestBundleSaveOpenWithoutOriginals(t *testing.T) {
	t.Setenv("SHEETSMITH_CONFIG_DIR", t.TempDir())
	dir := t.TempDir()
	imgs := filepath.Join(dir, "imgs")
	os.Mkdir(imgs, 0o755)
	red := writePNG(t, imgs, "red.png", 40, 30, color.NRGBA{255, 0, 0, 255})
	blue := writePNG(t, imgs, "blue.png", 30, 40, color.NRGBA{0, 0, 255, 255})

	e := New(nil)
	res := e.Import([]string{red, blue}, -1)
	if _, err := e.Duplicate(res.Added[0], false); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "sheet")
	v, err := e.SaveBundle(p)
	if err != nil {
		t.Fatal(err)
	}
	if !v.Bundle || v.Dirty || v.FilePath != p+".sheetsmith" {
		t.Fatalf("after SaveBundle: bundle=%v dirty=%v path=%s", v.Bundle, v.Dirty, v.FilePath)
	}
	os.RemoveAll(imgs)

	e2 := New(nil)
	v, err = e2.Open(v.FilePath)
	if err != nil {
		t.Fatal(err)
	}
	if !v.Bundle || len(v.Stickers) != 3 {
		t.Fatalf("bundle=%v stickers=%d", v.Bundle, len(v.Stickers))
	}
	waitAll(t, e2)
	for _, s := range e2.State().Stickers {
		if s.Status != StatusReady || !strings.HasPrefix(s.Source, BundleCacheDir()) {
			t.Fatalf("sticker %s: %s %s (%s)", s.Name, s.Status, s.Error, s.Source)
		}
	}
	if len(e2.MissingSources()) != 0 {
		t.Fatal("bundle images reported missing")
	}

	// Saving keeps it a bundle (Save As too), and New forgets it.
	if _, err := e2.Rename(v.Stickers[0].ID, "Red"); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(dir, "copy.sheetsmith")
	if v, err = e2.Save(other); err != nil || !v.Bundle || !document.IsBundle(other) {
		t.Fatalf("save as: bundle=%v isBundle=%v err=%v", v.Bundle, document.IsBundle(other), err)
	}
	if v := e2.NewDocument(); v.Bundle {
		t.Fatal("new document is a bundle")
	}
}

func TestPlainSaveOverBundleStaysBundle(t *testing.T) {
	t.Setenv("SHEETSMITH_CONFIG_DIR", t.TempDir())
	dir := t.TempDir()
	red := writePNG(t, dir, "red.png", 10, 10, color.NRGBA{255, 0, 0, 255})
	e := New(nil)
	e.Import([]string{red}, -1)
	p := filepath.Join(dir, "b.sheetsmith")
	if _, err := e.SaveBundle(p); err != nil {
		t.Fatal(err)
	}
	// A different editor (e.g. a restored autosave) saving to that path
	// must not replace the bundle with a plain file.
	e2 := New(nil)
	e2.Import([]string{red}, -1)
	if v, err := e2.Save(p); err != nil || !v.Bundle || !document.IsBundle(p) {
		t.Fatalf("bundle=%v isBundle=%v err=%v", v.Bundle, document.IsBundle(p), err)
	}
}

func TestSavePlainRecordsRelativePaths(t *testing.T) {
	dir := t.TempDir()
	red := writePNG(t, dir, "red.png", 10, 10, color.NRGBA{255, 0, 0, 255})
	e := New(nil)
	e.Import([]string{red}, -1)
	p := filepath.Join(dir, "p.sheetsmith")
	if _, err := e.Save(p); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	if !strings.Contains(string(b), `"relSource": "red.png"`) {
		t.Fatalf("no relative path in %s", b)
	}
}

func TestRelinkFindsImagesInTheSameFolder(t *testing.T) {
	dir := t.TempDir()
	old := filepath.Join(dir, "old")
	os.Mkdir(old, 0o755)
	a := writePNG(t, old, "a.png", 10, 10, color.NRGBA{255, 0, 0, 255})
	b := writePNG(t, old, "B.png", 10, 10, color.NRGBA{0, 255, 0, 255})
	c := writePNG(t, old, "c.png", 10, 10, color.NRGBA{0, 0, 255, 255})
	e := New(nil)
	res := e.Import([]string{a, b, c}, -1)
	e.Duplicate(res.Added[0], false)

	// a and B move to a new folder (B's name changes case), c disappears.
	moved := filepath.Join(dir, "moved")
	os.Mkdir(moved, 0o755)
	os.Rename(a, filepath.Join(moved, "a.png"))
	os.Rename(b, filepath.Join(moved, "b.PNG"))
	os.Remove(c)

	missing := e.MissingSources()
	if len(missing) != 3 || missing[0].Name != "a.png" || len(missing[0].Stickers) != 2 {
		t.Fatalf("missing = %+v", missing)
	}
	r, err := e.Relink(a, filepath.Join(moved, "a.png"))
	if err != nil {
		t.Fatal(err)
	}
	if r.Relinked != 2 || len(r.Missing) != 1 || r.Missing[0].Source != c {
		t.Fatalf("relinked=%d missing=%+v", r.Relinked, r.Missing)
	}
	srcs := map[string]int{}
	for _, s := range r.View.Stickers {
		srcs[s.Source]++
	}
	if srcs[filepath.Join(moved, "a.png")] != 2 || srcs[filepath.Join(moved, "b.PNG")] != 1 || srcs[c] != 1 {
		t.Fatalf("sources = %v", srcs)
	}
	if !r.View.Dirty || !r.View.CanUndo {
		t.Fatal("relink should be an undoable change")
	}
	if v := e.Undo(); v.Stickers[0].Source != a {
		t.Fatalf("undo: %s", v.Stickers[0].Source)
	}
}

func TestRelinkRejectsBadFiles(t *testing.T) {
	dir := t.TempDir()
	a := writePNG(t, dir, "a.png", 10, 10, color.NRGBA{255, 0, 0, 255})
	e := New(nil)
	e.Import([]string{a}, -1)
	txt := filepath.Join(dir, "notes.txt")
	os.WriteFile(txt, []byte("hi"), 0o644)
	for _, p := range []string{txt, filepath.Join(dir, "nope.png"), dir} {
		if _, err := e.Relink(a, p); err == nil {
			t.Errorf("relink to %s: no error", p)
		}
	}
	other := writePNG(t, dir, "z.png", 10, 10, color.NRGBA{0, 0, 0, 255})
	if _, err := e.Relink("/not/used.png", other); err == nil {
		t.Error("relinking an unused source: no error")
	}
}
