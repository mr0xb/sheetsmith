package editor

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"

	"sheetsmith/internal/document"
	"sheetsmith/internal/params"
	"sheetsmith/internal/render"
)

func TestTextStickerLifecycle(t *testing.T) {
	e := New(nil)
	res := e.AddText(-1, nil)
	if len(res.Added) != 1 || len(res.Skipped) != 0 {
		t.Fatalf("AddText: %+v", res)
	}
	id := res.Added[0]
	s, _ := find(res.View, id)
	if s.Cell != 0 || s.Status != StatusReady || s.Name != "Text" || !s.OnSheet {
		t.Fatalf("new text sticker: %+v", s)
	}

	// Editing the text renames the sticker; typing coalesces into one undo step.
	txt := *s.Text.Clone()
	for _, v := range []string{"J", "Ja", "Jane Doe\n1 Main St"} {
		txt.Text = v
		if _, err := e.SetText(id, txt, Change{Continuous: true}); err != nil {
			t.Fatal(err)
		}
	}
	v := e.State()
	s, _ = find(v, id)
	if s.Name != "Jane Doe" || s.Text.Text != "Jane Doe\n1 Main St" {
		t.Fatalf("after SetText: name %q text %q", s.Name, s.Text.Text)
	}
	key := s.PreviewKey
	v = e.Undo()
	if s, _ = find(v, id); s.Text.Text != "Text" || s.PreviewKey == key {
		t.Fatalf("undo: %q", s.Text.Text)
	}
	e.Redo()

	// A user-chosen name is kept when the text changes.
	e.Rename(id, "Return address")
	txt.Text = "John"
	v, _ = e.SetText(id, txt, Change{})
	if s, _ = find(v, id); s.Name != "Return address" {
		t.Errorf("custom name replaced: %q", s.Name)
	}

	// Preview renders text pixels.
	b, err := e.Preview(context.Background(), id, 1)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(b))
	if err != nil || !hasInk(img) {
		t.Fatalf("preview has no ink: %v", err)
	}

	// Duplicates get their own text layer.
	v, _ = e.Duplicate(id, false)
	dup := v.Stickers[1]
	txt.Text = "Only the original"
	e.SetText(id, txt, Change{})
	if d, _ := find(e.State(), dup.ID); d.Text.Text != "John" {
		t.Errorf("duplicate shares text: %q", d.Text.Text)
	}

	// Exports (with die-cut and cut lines) work without a source image.
	tr := params.Defaults(render.TransformSpecs())
	tr["dieCut"] = true
	e.SetTransform(id, tr, Change{})
	for _, ex := range []string{"pdf", "png", "svg", "dxf"} {
		out := &memOutput{}
		if _, err := e.Export(context.Background(), ex, params.Values{"dpi": "150", "cutLines": "used"}, out.open, nil); err != nil {
			t.Fatalf("%s: %v", ex, err)
		}
		if out.pages[0].Len() < 200 {
			t.Fatalf("%s: output too small", ex)
		}
		if ex == "svg" && strings.Count(out.pages[0].String(), "<path") < 2 {
			t.Errorf("svg: expected a die-cut path and a cell path:\n%s", out.pages[0].String())
		}
	}
	if d, err := e.CutPreview(context.Background(), id); err != nil || d == "" {
		t.Errorf("cut preview: %q %v", d, err)
	}
}

func TestAddTextFillsNextCellAndAddsPages(t *testing.T) {
	e := New(nil)
	e.SetLayout(document.LayoutConfig{Type: "grid", Values: params.Values{"rows": 1.0, "cols": 2.0}}, Change{})
	e.AddText(-1, nil)
	e.AddText(-1, nil)
	res := e.AddText(1, nil) // full: goes onto a new page
	v := res.View
	if v.Pages != 2 {
		t.Fatalf("pages = %d", v.Pages)
	}
	if s, _ := find(v, res.Added[0]); s.Cell != 2 {
		t.Errorf("third text sticker in cell %d, want 2", s.Cell)
	}

	// Item layouts: the sticker just joins the pack.
	e2 := New(nil)
	e2.SetLayout(document.LayoutConfig{Type: "pack"}, Change{})
	r := e2.AddText(-1, nil)
	if s, _ := find(r.View, r.Added[0]); !s.OnSheet {
		t.Errorf("text sticker not placed in pack layout: %+v", s)
	}
}

func TestTextOverImageSticker(t *testing.T) {
	dir := t.TempDir()
	p := writePNG(t, dir, "bg.png", 100, 100, color.NRGBA{255, 255, 0, 255})
	e := New(nil)
	id := e.Import([]string{p}, -1).Added[0]
	waitAll(t, e)
	v, err := e.SetText(id, *render.NewText("SALE"), Change{})
	if err != nil {
		t.Fatal(err)
	}
	if s, _ := find(v, id); s.Name != "bg.png" || s.Text == nil {
		t.Errorf("caption on image sticker: %+v", s)
	}
}

func hasInk(img image.Image) bool {
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if _, _, _, a := img.At(x, y).RGBA(); a > 0x8000 {
				return true
			}
		}
	}
	return false
}
