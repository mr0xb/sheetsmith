package editor

import (
	"image/color"
	"testing"

	"sheetsmith/internal/layout"
)

// Tests for interactions between features that were built on separate
// branches: auto-pack rotation × low-res warning, text stickers × low-res.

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
