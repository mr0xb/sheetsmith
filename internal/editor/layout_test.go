package editor

import (
	"context"
	"image/color"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"sheetsmith/internal/document"
	"sheetsmith/internal/params"
)

func manyPNGs(t *testing.T, n int) []string {
	dir := t.TempDir()
	var out []string
	for i := 0; i < n; i++ {
		w, h := 100+i*13%120, 80+i*29%140 // mixed aspect ratios
		out = append(out, writePNG(t, dir, "img"+string(rune('a'+i%26))+string(rune('a'+i/26))+".png", w, h, color.NRGBA{uint8(i * 9), 120, 200, 255}))
	}
	return out
}

func waitAll(t *testing.T, e *Editor) {
	t.Helper()
	for _, s := range e.State().Stickers {
		if _, err := e.Preview(context.Background(), s.ID, 0.25); err != nil {
			t.Fatal(err)
		}
	}
}

func TestImportAddsPagesWhenFull(t *testing.T) {
	e := New(nil)
	res := e.Import(manyPNGs(t, 15), -1) // default grid holds 12 per page
	v := res.View
	if v.Pages != 2 || len(v.Cells) != 24 {
		t.Fatalf("pages=%d cells=%d", v.Pages, len(v.Cells))
	}
	for _, s := range v.Stickers {
		if !s.OnSheet {
			t.Fatalf("%s was left off the sheet", s.Name)
		}
	}
	// Removing page 1 takes its stickers off the sheet; undo restores.
	v, err := e.RemovePage(0)
	if err != nil || v.Pages != 1 {
		t.Fatalf("remove page: %v pages=%d", err, v.Pages)
	}
	off := 0
	for _, s := range v.Stickers {
		if !s.OnSheet {
			off++
		}
	}
	if off != 12 {
		t.Fatalf("%d stickers off-sheet, want 12", off)
	}
	if v = e.Undo(); v.Pages != 2 {
		t.Fatal("undo didn't restore the page")
	}

	// Multi-page export: one PDF with 2 pages; PNG writes 2 files.
	pdf := &memOutput{}
	if _, err := e.Export(context.Background(), "pdf", params.Values{"dpi": "150"}, pdf.open, nil); err != nil {
		t.Fatal(err)
	}
	if len(pdf.pages) != 1 {
		t.Fatalf("PDF wrote %d files", len(pdf.pages))
	}
	if pdfinfo, err := exec.LookPath("pdfinfo"); err == nil {
		p := filepath.Join(t.TempDir(), "multi.pdf")
		writeFile(t, p, pdf.pages[0].Bytes())
		out, _ := exec.Command(pdfinfo, p).CombinedOutput()
		if !regexp.MustCompile(`Pages:\s+2\n`).Match(out) {
			t.Fatalf("pdfinfo:\n%s", out)
		}
	}
	png := &memOutput{}
	if _, err := e.Export(context.Background(), "png", params.Values{"dpi": "150"}, png.open, nil); err != nil || len(png.pages) != 2 {
		t.Fatalf("png pages=%d err=%v", len(png.pages), err)
	}
}

func TestLabelTemplateSetsPaper(t *testing.T) {
	e := New(nil)
	v, err := e.SetLayout(document.LayoutConfig{Type: "labels", Values: params.Values{"template": "avery-l7160"}}, Change{})
	if err != nil {
		t.Fatal(err)
	}
	if v.Page.SizeID != "a4" || len(v.Cells) != 21 {
		t.Fatalf("paper=%s cells=%d", v.Page.SizeID, len(v.Cells))
	}
}

func TestPackAndFree(t *testing.T) {
	e := New(nil)
	e.SetLayout(document.LayoutConfig{Type: "pack"}, Change{})
	res := e.Import(manyPNGs(t, 6), -1)
	waitAll(t, e)
	v := e.State()
	if v.Arrange != "pack" || len(v.Cells) != 6 {
		t.Fatalf("arrange=%q cells=%d", v.Arrange, len(v.Cells))
	}
	// Cells follow each image's aspect ratio.
	for i, s := range v.Stickers {
		c := v.Cells[s.Cell].Rect
		w, h, _ := e.sources.size(s.Source)
		if got, want := c.W/c.H, float64(w)/float64(h); got < want*0.98 || got > want*1.02 {
			t.Fatalf("sticker %d aspect %.3f, want %.3f", i, got, want)
		}
	}
	id := res.Added[0]
	v, _ = e.SetStickerSize(id, 300, 150, Change{})
	if c := v.Cells[0].Rect; c.W != 300 || c.H != 150 {
		t.Fatalf("custom size not applied: %+v", c)
	}
	if _, err := e.SetStickerPos(id, 10, 10, 0, Change{}); err == nil {
		t.Fatal("positioning should need the free layout")
	}

	e.SetLayout(document.LayoutConfig{Type: "free"}, Change{})
	v, err := e.SetStickerPos(id, 200, 300, 0, Change{})
	if err != nil {
		t.Fatal(err)
	}
	if c := v.Cells[0].Rect; c.X != 200 || c.Y != 300 {
		t.Fatalf("free position: %+v", c)
	}

	// Fill adds copies only while they fit on the existing page(s).
	before := len(e.State().Stickers)
	v, err = e.Duplicate(res.Added[1], true)
	if err != nil || len(v.Stickers) <= before || v.Pages != 1 {
		t.Fatalf("fill: err=%v stickers %d→%d pages=%d", err, before, len(v.Stickers), v.Pages)
	}
}

func TestMarksWarning(t *testing.T) {
	e := New(nil)
	e.Import(manyPNGs(t, 2), -1)
	// Default margins (0.25 in) put stickers inside the Silhouette clear zone.
	rep, err := e.Export(context.Background(), "pdf", params.Values{"dpi": "150", "marks": "silhouette"}, (&memOutput{}).open, nil)
	warn := rep.Warnings
	if err != nil || len(warn) == 0 || !strings.Contains(warn[0], "registration mark") {
		t.Fatalf("expected a registration mark warning, got %v %v", warn, err)
	}
	e.SetLayout(document.LayoutConfig{Type: "grid", Values: params.Values{"marginX": 72.0, "marginY": 72.0}}, Change{})
	rep, _ = e.Export(context.Background(), "pdf", params.Values{"dpi": "150", "marks": "silhouette"}, (&memOutput{}).open, nil)
	warn = rep.Warnings
	if len(warn) != 0 {
		t.Fatalf("1 in margins should be clear, got %v", warn)
	}
}

// Switching layouts keeps every page and every sticker on the sheet, even
// from item layouts (which don't store their page count) or into a layout
// that fits fewer stickers per page.
func TestSetLayoutKeepsPages(t *testing.T) {
	imgs := manyPNGs(t, 40)
	for _, from := range []string{"pack", "free", "labels", "honeycomb"} {
		for _, to := range []string{"grid", "honeycomb"} {
			if from == to {
				continue
			}
			e := New(nil)
			if _, err := e.SetLayout(document.LayoutConfig{Type: from}, Change{}); err != nil {
				t.Fatal(err)
			}
			before := e.Import(imgs, -1).View.Pages
			v, err := e.SetLayout(document.LayoutConfig{Type: to}, Change{})
			if err != nil {
				t.Fatal(err)
			}
			if v.Pages < before {
				t.Errorf("%s -> %s: %d pages, had %d", from, to, v.Pages, before)
			}
			for _, s := range v.Stickers {
				if !s.OnSheet {
					t.Errorf("%s -> %s: %s fell off the sheet", from, to, s.Name)
					break
				}
			}
		}
	}
}

// Fitting the Cricut area keeps every sticker on the sheet: turning it on
// adds pages, and auto-arrange compacts into the area on as many pages as needed.
func TestCricutFitAddsPages(t *testing.T) {
	e := New(nil)
	v := e.Import(manyPNGs(t, 24), -1).View // default grid: 12 per page
	if v.Pages != 2 {
		t.Fatalf("pages=%d", v.Pages)
	}
	v, err := e.SetLayout(document.LayoutConfig{Type: "grid", Values: params.Values{"cricut": true}}, Change{})
	if err != nil {
		t.Fatal(err)
	}
	if v.PerPage >= 12 {
		t.Fatalf("the area should hold fewer than 12 default cells, got %d", v.PerPage)
	}
	check := func(what string, v View) {
		t.Helper()
		for _, s := range v.Stickers {
			if !s.OnSheet {
				t.Fatalf("%s: %s fell off the sheet (pages=%d per=%d)", what, s.Name, v.Pages, v.PerPage)
			}
		}
	}
	check("turning on", v)

	// Leave gaps, then auto-arrange: everything is packed from the start
	// and still on the sheet.
	if _, err := e.RemoveStickers([]string{v.Stickers[0].ID, v.Stickers[3].ID}); err != nil {
		t.Fatal(err)
	}
	v, _ = e.AutoArrange()
	check("auto-arrange", v)
	if want := (22 + v.PerPage - 1) / v.PerPage; v.Pages < want {
		t.Fatalf("pages=%d, want at least %d", v.Pages, want)
	}

	// The Cricut fit survives a layout change made from the panel.
	v, _ = e.SetLayout(document.LayoutConfig{Type: "honeycomb", Values: params.Values{"cricut": true}}, Change{})
	check("honeycomb", v)
}
