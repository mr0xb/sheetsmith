package document

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRelativeSourceFallback(t *testing.T) {
	root := t.TempDir()
	proj := filepath.Join(root, "Stickers")
	img := writeFile(t, filepath.Join(proj, "art", "cat.png"), "x")
	outside := writeFile(t, filepath.Join(root, "elsewhere", "dog.png"), "y")
	d := New()
	d.Stickers = []*Sticker{NewSticker(img, 0), NewSticker(outside, 1)}
	p := filepath.Join(proj, "sheet.sheetsmith")
	d.SetRelativeSources(proj)
	if d.Stickers[0].RelSource != "art/cat.png" || d.Stickers[1].RelSource != "../elsewhere/dog.png" {
		t.Fatalf("rel = %q, %q", d.Stickers[0].RelSource, d.Stickers[1].RelSource)
	}
	if err := d.Save(p); err != nil {
		t.Fatal(err)
	}

	// Unchanged location: absolute paths win.
	got, err := Load(p)
	if err != nil || got.Stickers[0].Source != img {
		t.Fatalf("load: %v %+v", err, got)
	}

	// Move the project folder (with its art) somewhere else.
	moved := filepath.Join(root, "Archive", "Stickers 2025")
	os.MkdirAll(filepath.Dir(moved), 0o755)
	if err := os.Rename(proj, moved); err != nil {
		t.Fatal(err)
	}
	got, err = Load(filepath.Join(moved, "sheet.sheetsmith"))
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(moved, "art", "cat.png"); got.Stickers[0].Source != want {
		t.Fatalf("source = %q, want %q", got.Stickers[0].Source, want)
	}
	// dog.png didn't move, so its absolute path still works.
	if got.Stickers[1].Source != outside {
		t.Fatalf("outside source = %q", got.Stickers[1].Source)
	}
}

func TestResolveSourcesLeavesMissingAlone(t *testing.T) {
	d := New()
	s := NewSticker("/nowhere/cat.png", 0)
	s.RelSource = "art/cat.png"
	d.Stickers = []*Sticker{s, {ID: "text"}} // a sticker without an image is skipped
	if n := d.ResolveSources(t.TempDir()); n != 0 || s.Source != "/nowhere/cat.png" {
		t.Fatalf("n=%d source=%q", n, s.Source)
	}
}

// Files written before relative paths existed still load.
func TestLoadVersion1File(t *testing.T) {
	dir := t.TempDir()
	img := writeFile(t, filepath.Join(dir, "a.png"), "x")
	p := writeFile(t, filepath.Join(dir, "old.sheetsmith"), `{
  "version": 1,
  "page": {"sizeId": "letter", "landscape": false, "customW": 0, "customH": 0, "background": "#ffffff"},
  "layout": {"type": "grid", "values": {"rows": 3}},
  "stickers": [{"id": "s1", "name": "a.png", "source": "`+filepath.ToSlash(img)+`", "cell": 0,
    "transform": {"fit": "cover"}, "adjustments": [], "rev": 3}],
  "pages": 1
}`)
	d, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if d.Version != CurrentVersion || len(d.Stickers) != 1 || d.Stickers[0].Source != filepath.ToSlash(img) || d.Stickers[0].RelSource != "" {
		t.Fatalf("doc = %+v, sticker = %+v", d, d.Stickers[0])
	}
}
