package editor

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"testing"

	"sheetsmith/internal/document"
	"sheetsmith/internal/layout"
	"sheetsmith/internal/params"
)

// tallMarked writes a 250×375 px blue image with a red top-left corner.
func tallMarked(t *testing.T) string {
	img := image.NewNRGBA(image.Rect(0, 0, 250, 375))
	for y := 0; y < 375; y++ {
		for x := 0; x < 250; x++ {
			c := []uint8{30, 60, 220, 255}
			if x < 60 && y < 60 {
				c = []uint8{230, 20, 20, 255}
			}
			copy(img.Pix[y*img.Stride+x*4:], c)
		}
	}
	p := filepath.Join(t.TempDir(), "tall.png")
	f, _ := os.Create(p)
	png.Encode(f, img)
	f.Close()
	return p
}

func TestPackRotationExports(t *testing.T) {
	e := New(nil)
	src := tallMarked(t)
	paths := make([]string, 8)
	for i := range paths {
		paths[i] = src
	}
	// 2.5" × 3.75" stickers: 6 fit upright on Letter, 8 with rotation.
	cfg := document.LayoutConfig{Type: "pack", Values: params.Values{"size": 3.75 * 72}}
	e.SetLayout(cfg, Change{})
	e.Import(paths, -1)
	waitAll(t, e)
	if v := e.State(); v.Pages != 2 {
		t.Fatalf("upright: %d pages, want 2", v.Pages)
	}
	keyBefore := e.State().Stickers[7].PreviewKey

	cfg.Values["rotate"] = true
	v, err := e.SetLayout(cfg, Change{})
	if err != nil {
		t.Fatal(err)
	}
	if v.Pages != 1 {
		t.Fatalf("with rotation: %d pages, want 1", v.Pages)
	}
	var rot []layout.Cell
	var rotID string
	for _, s := range v.Stickers {
		if c := v.Cells[s.Cell]; c.Rotated {
			rot = append(rot, c)
			rotID = s.ID
			if s.PreviewKey == keyBefore && s.ID == v.Stickers[7].ID {
				t.Error("preview key must change when the sticker turns")
			}
		}
	}
	if len(rot) != 2 {
		t.Fatalf("%d rotated cells, want 2", len(rot))
	}

	// The preview is the footprint's shape.
	b, err := e.Preview(context.Background(), rotID, 1)
	if err != nil {
		t.Fatal(err)
	}
	pv, _ := png.Decode(bytes.NewReader(b))
	if pv.Bounds().Dx() <= pv.Bounds().Dy() {
		t.Fatalf("rotated preview is %v, want landscape", pv.Bounds())
	}

	// PNG export: the red corner of each turned sticker is at its
	// footprint's top-right; the top-left is blue.
	out := &memOutput{}
	if _, err := e.Export(context.Background(), "png", params.Values{"dpi": "150"}, out.open, nil); err != nil {
		t.Fatal(err)
	}
	page, err := png.Decode(bytes.NewReader(out.pages[0].Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	k := 150.0 / 72
	red := func(x, y float64) bool {
		r, g, b, _ := page.At(int(x*k), int(y*k)).RGBA()
		return r>>8 > 200 && g>>8 < 60 && b>>8 < 60
	}
	for _, c := range rot {
		r := c.Rect
		if !red(r.X+r.W-8, r.Y+8) || red(r.X+8, r.Y+8) {
			t.Fatalf("turned sticker at %+v is not turned clockwise in the PNG", r)
		}
	}

	// SVG cut lines: one rectangle per sticker, matching each footprint.
	svg := &memOutput{}
	if _, err := e.Export(context.Background(), "svg", nil, svg.open, nil); err != nil {
		t.Fatal(err)
	}
	re := regexp.MustCompile(`<path d="M([\d.]+) ([\d.]+)L([\d.]+) ([\d.]+)L([\d.]+) ([\d.]+)L`)
	found := 0
	for _, m := range re.FindAllStringSubmatch(svg.pages[0].String(), -1) {
		f := func(i int) float64 { v, _ := strconv.ParseFloat(m[i], 64); return v }
		w, h := f(3)-f(1), f(6)-f(4)
		for _, c := range rot {
			if abs(f(1)-c.Rect.X) < 0.01 && abs(f(2)-c.Rect.Y) < 0.01 && abs(w-c.Rect.W) < 0.01 && abs(h-c.Rect.H) < 0.01 {
				found++
			}
		}
	}
	if found != 2 {
		t.Fatalf("found %d cut rectangles matching the turned footprints, want 2", found)
	}
}

func abs(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}
