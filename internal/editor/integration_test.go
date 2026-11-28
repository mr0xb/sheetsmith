package editor

import (
	"image/color"
	"os"
	"path/filepath"
	"testing"

	"sheetsmith/internal/document"
	"sheetsmith/internal/layout"
	"sheetsmith/internal/render"
)

// Tests for interactions between features that were built on separate
// branches: auto-pack rotation × low-res warning, text stickers × low-res,
// text stickers × project bundles, autosave × project bundles.

// A sticker auto-pack turned 90° prints at the same resolution as upright:
// DPI is measured in the sticker's own frame, not its rotated footprint.
func TestEffectiveDPIIgnoresAutoPackTurn(t *testing.T) {
	dir := t.TempDir()
	tall := writePNG(t, dir, "tall.png", 300, 600, color.NRGBA{200, 60, 60, 255}) // 1 × 2 in at 300 DPI
	e := New(nil)
	e.Import([]string{tall}, -1)
	waitAll(t, e)
	s := e.doc.Stickers[0]

	upright := layout.Cell{Rect: layout.Rect{W: 72, H: 144}}
	turned := layout.Cell{Rect: layout.Rect{W: 144, H: 72}, Rotated: true}
	a, b := e.resolution(s, upright, true), e.resolution(s, turned, true)
	if a.EffectiveDPI != 300 || b != a {
		t.Fatalf("upright %+v, turned %+v; want both 300 DPI", a, b)
	}
}

// Text-only stickers have no pixels to run out of: never a DPI warning.
func TestTextStickerHasNoDPIWarning(t *testing.T) {
	e := New(nil)
	res := e.AddText(-1, nil)
	if len(res.Added) != 1 {
		t.Fatalf("added %v", res.Added)
	}
	v := e.State()
	s, ok := find(v, res.Added[0])
	if !ok {
		t.Fatal("text sticker not in view")
	}
	if s.DPIWarning != "" || s.EffectiveDPI != 0 {
		t.Fatalf("text sticker resolution = %+v", s.Resolution)
	}
}

// A bundle with a text sticker (no image file) saves, and reopens with its
// text intact even after the image files are gone.
func TestBundleWithTextSticker(t *testing.T) {
	t.Setenv("SHEETSMITH_CONFIG_DIR", t.TempDir())
	dir := t.TempDir()
	img := writePNG(t, dir, "red.png", 40, 30, color.NRGBA{255, 0, 0, 255})

	e := New(nil)
	e.Import([]string{img}, -1)
	res := e.AddText(-1, &render.Text{Text: "Hello bundle", Font: "Go"})
	if len(res.Added) != 1 {
		t.Fatalf("added %v", res.Added)
	}
	if missing := e.MissingSources(); len(missing) != 0 {
		t.Fatalf("text sticker reported as a missing image: %+v", missing)
	}
	v, err := e.SaveBundle(filepath.Join(dir, "labels"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(img); err != nil {
		t.Fatal(err)
	}

	e2 := New(nil)
	if _, err := e2.Open(v.FilePath); err != nil {
		t.Fatal(err)
	}
	waitAll(t, e2)
	var text, image int
	for _, s := range e2.State().Stickers {
		switch {
		case s.Text != nil && s.Text.Text == "Hello bundle" && s.Source == "":
			text++
		case s.Source != "" && s.Status == StatusReady:
			image++
		}
	}
	if text != 1 || image != 1 {
		t.Fatalf("after reopening: %d text sticker(s), %d loaded image(s); want 1 and 1", text, image)
	}
	if missing := e2.MissingSources(); len(missing) != 0 {
		t.Fatalf("missing after reopening: %+v", missing)
	}
}

// Restoring autosaved work takes the bundle flag from the restored sheet's
// own file, not from whatever sheet was open before.
func TestRestoreResetsBundleFlag(t *testing.T) {
	t.Setenv("SHEETSMITH_CONFIG_DIR", t.TempDir())
	dir := t.TempDir()
	e := New(nil)
	e.Import([]string{writePNG(t, dir, "red.png", 40, 30, color.NRGBA{255, 0, 0, 255})}, -1)
	v, err := e.SaveBundle(filepath.Join(dir, "packed"))
	if err != nil || !v.Bundle {
		t.Fatalf("SaveBundle: bundle=%v err=%v", v.Bundle, err)
	}
	if v := e.Restore(document.New(), ""); v.Bundle {
		t.Fatal("untitled restored sheet still flagged as a bundle")
	}
	if v := e.Restore(document.New(), v.FilePath); !v.Bundle {
		t.Fatal("sheet restored from a bundle file not flagged as a bundle")
	}
}
