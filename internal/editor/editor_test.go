package editor

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"sheetsmith/internal/adjust"
	"sheetsmith/internal/document"
	"sheetsmith/internal/params"
)

func writePNG(t *testing.T, dir, name string, w, h int, c color.NRGBA) string {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = c.R, c.G, c.B, c.A
	}
	p := filepath.Join(dir, name)
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestImportPlaceUndoExport(t *testing.T) {
	dir := t.TempDir()
	red := writePNG(t, dir, "red.png", 400, 300, color.NRGBA{255, 0, 0, 255})
	blue := writePNG(t, dir, "blue.png", 300, 400, color.NRGBA{0, 0, 255, 128})
	bad := filepath.Join(dir, "notes.txt")
	os.WriteFile(bad, []byte("hi"), 0o644)

	e := New(nil)
	res := e.Import([]string{red, blue, bad}, -1)
	if len(res.Added) != 2 || len(res.Skipped) != 1 {
		t.Fatalf("added=%v skipped=%v", res.Added, res.Skipped)
	}
	v := res.View
	if len(v.Cells) != 12 { // default 3×4 grid
		t.Fatalf("cells = %d", len(v.Cells))
	}
	if v.Stickers[0].Cell != 0 || v.Stickers[1].Cell != 1 {
		t.Fatalf("placement %d %d", v.Stickers[0].Cell, v.Stickers[1].Cell)
	}

	// Independent adjustments per sticker.
	inst, _ := adjust.NewInstance("brightness-contrast")
	inst.Values["brightness"] = 50.0
	id0, id1 := res.Added[0], res.Added[1]
	// Sources load asynchronously and the preview key includes load status,
	// so wait for them before capturing a key to compare against.
	waitAll(t, e)
	k1 := e.State().Stickers[1].PreviewKey
	v, err := e.SetAdjustments(id0, []adjust.Instance{inst}, Change{})
	if err != nil {
		t.Fatal(err)
	}
	if len(v.Stickers[0].Adjustments) != 1 || len(v.Stickers[1].Adjustments) != 0 {
		t.Fatal("adjustment leaked between stickers")
	}
	if v.Stickers[1].PreviewKey != k1 {
		t.Fatal("unrelated sticker preview key changed")
	}

	// Continuous edits coalesce into one undo step.
	for _, b := range []float64{10, 20, 30} {
		inst.Values["brightness"] = b
		e.SetAdjustments(id0, []adjust.Instance{inst}, Change{Continuous: true})
	}
	v = e.Undo()
	if got := v.Stickers[0].Adjustments[0].Values.Float("brightness", 0); got != 50 {
		t.Fatalf("after undo brightness = %v, want 50", got)
	}
	v = e.Redo()
	if got := v.Stickers[0].Adjustments[0].Values.Float("brightness", 0); got != 30 {
		t.Fatalf("after redo brightness = %v, want 30", got)
	}

	// Swap cells.
	v, _ = e.MoveSticker(id1, 0)
	if s, _ := find(v, id1); s.Cell != 0 {
		t.Fatal("move failed")
	}
	if s, _ := find(v, id0); s.Cell != 1 {
		t.Fatal("swap failed")
	}

	// Fill the rest of the sheet with copies.
	v, err = e.Duplicate(id0, true)
	if err != nil || len(v.Stickers) != 12 {
		t.Fatalf("fill: %v, %d stickers", err, len(v.Stickers))
	}

	// Preview renders.
	b, err := e.Preview(context.Background(), id0, 1)
	if err != nil {
		t.Fatal(err)
	}
	pimg, err := png.Decode(bytes.NewReader(b))
	if err != nil || pimg.Bounds().Dx() < 10 {
		t.Fatalf("preview: %v", err)
	}

	// Exports.
	for _, ex := range []string{"pdf", "png", "jpeg"} {
		bufs := &memOutput{}
		vals := params.Values{"dpi": "150", "cutLines": "all"}
		if _, err := e.Export(context.Background(), ex, vals, bufs.open, nil); err != nil {
			t.Fatalf("%s: %v", ex, err)
		}
		out := bufs.pages[0]
		if out.Len() < 1000 {
			t.Fatalf("%s: output too small", ex)
		}
		if ex == "pdf" {
			p := filepath.Join(dir, "out.pdf")
			os.WriteFile(p, out.Bytes(), 0o644)
			if path, err := exec.LookPath("pdfinfo"); err == nil {
				o, err := exec.Command(path, p).CombinedOutput()
				if err != nil || !bytes.Contains(o, []byte("612 x 792 pts")) {
					t.Fatalf("pdfinfo: %v\n%s", err, o)
				}
			}
		}
	}

	// Save / load round-trip.
	pp := filepath.Join(dir, "sheet")
	v, err = e.Save(pp)
	if err != nil || filepath.Ext(v.FilePath) != ".sheetsmith" {
		t.Fatalf("save: %v %s", err, v.FilePath)
	}
	d, err := document.Load(v.FilePath)
	if err != nil || len(d.Stickers) != 12 {
		t.Fatalf("load: %v", err)
	}
}

func TestLayoutShrinkKeepsStickers(t *testing.T) {
	dir := t.TempDir()
	e := New(nil)
	var paths []string
	for _, n := range []string{"a.png", "b.png", "c.png"} {
		paths = append(paths, writePNG(t, dir, n, 50, 50, color.NRGBA{0, 255, 0, 255}))
	}
	e.Import(paths, -1)
	v, err := e.SetLayout(document.LayoutConfig{Type: "grid", Values: params.Values{"rows": 1.0, "cols": 2.0}}, Change{})
	if err != nil {
		t.Fatal(err)
	}
	// The third sticker no longer fits on page 1, so a page is added for it.
	if len(v.Stickers) != 3 || v.Pages != 2 || !v.Stickers[2].OnSheet || v.Cells[v.Stickers[2].Cell].Page != 1 {
		t.Fatalf("third sticker should move to a new page 2 (pages=%d)", v.Pages)
	}
}

func find(v View, id string) (StickerView, bool) {
	for _, s := range v.Stickers {
		if s.ID == id {
			return s, true
		}
	}
	return StickerView{}, false
}

func TestWarningSurfacesInView(t *testing.T) {
	p := filepath.Join(t.TempDir(), "label.svg")
	os.WriteFile(p, []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><rect width="10" height="10"/><text>Hi</text></svg>`), 0o644)
	e := New(nil)
	res := e.Import([]string{p}, -1)
	if _, err := e.Preview(context.Background(), res.Added[0], 1); err != nil {
		t.Fatal(err) // waits for the load; a warning must not block rendering
	}
	s := e.State().Stickers[0]
	if s.Status != StatusReady || !strings.Contains(s.Warning, "text") {
		t.Fatalf("status=%s warning=%q", s.Status, s.Warning)
	}
	if _, err := e.Export(context.Background(), "pdf", params.Values{"dpi": "150"}, (&memOutput{}).open, nil); err != nil {
		t.Fatal(err)
	}
}

// memOutput collects exported files in memory, one buffer per page.
type memOutput struct{ pages []*bytes.Buffer }

type nopCloser struct{ *bytes.Buffer }

func (nopCloser) Close() error { return nil }

func (m *memOutput) open(page int) (io.WriteCloser, error) {
	for len(m.pages) <= page {
		m.pages = append(m.pages, &bytes.Buffer{})
	}
	return nopCloser{m.pages[page]}, nil
}

func writeFile(t *testing.T, p string, b []byte) {
	t.Helper()
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
}
