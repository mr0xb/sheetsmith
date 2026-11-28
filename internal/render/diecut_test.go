package render

import (
	"image"
	"math"
	"math/rand"
	"testing"

	"sheetsmith/internal/layout"
	"sheetsmith/internal/params"
)

func TestDistanceTransformExact(t *testing.T) {
	w, h := 23, 17
	r := rand.New(rand.NewSource(1))
	feat := make([]bool, w*h)
	for i := range feat {
		feat[i] = r.Intn(25) == 0
	}
	d := distanceTo(feat, w, h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			best := math.Inf(1)
			for j, f := range feat {
				if f {
					best = math.Min(best, math.Hypot(float64(x-j%w), float64(y-j/w)))
				}
			}
			if math.Abs(d[y*w+x]-best) > 1e-9 {
				t.Fatalf("(%d,%d): got %v want %v", x, y, d[y*w+x], best)
			}
		}
	}
}

// A red disc of radius 30 on transparency, centered in a 100×100 pt cell.
func disc(withHole bool) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, 100, 100))
	for y := 0; y < 100; y++ {
		for x := 0; x < 100; x++ {
			d := math.Hypot(float64(x)+0.5-50, float64(y)+0.5-50)
			if d <= 30 && !(withHole && d < 8) {
				copy(img.Pix[y*img.Stride+x*4:], []uint8{220, 20, 20, 255})
			}
		}
	}
	return img
}

func TestDieCut(t *testing.T) {
	cell := layout.Cell{Rect: layout.Rect{X: 10, Y: 20, W: 100, H: 100}, Shape: layout.ShapeEllipse}
	tr := params.Values{"dieCut": true, "dieCutWidth": 6.0, "dieCutSmooth": 0.0, "fit": "contain", "zoom": 100.0}
	req := Request{Source: disc(true), Cell: cell, PxPerPt: 2, Transform: tr}
	img := RenderCell(req)

	// "contain" with a 6 pt inset: the 100 pt source maps to 88 pt, so the
	// disc radius becomes 30·0.88 = 26.4 pt and the outline reaches 32.4 pt.
	px := func(rpt float64) [4]uint8 { return at(img, int(100+rpt*2), 100) } // along +x from the center
	if p := px(10); p[0] != 220 || p[3] != 255 {
		t.Errorf("artwork pixel = %v", p)
	}
	if p := px(29); p != [4]uint8{255, 255, 255, 255} {
		t.Errorf("backing pixel = %v, want opaque white", p)
	}
	if p := px(36); p[3] != 0 {
		t.Errorf("outside the outline = %v, want transparent", p)
	}
	if p := px(1); p != [4]uint8{255, 255, 255, 255} {
		t.Errorf("the hole in the artwork should be backed in white, got %v", p)
	}
	// The ellipse cell mask must not clip a die-cut sticker's corners.
	if a := at(img, 2, 2)[3]; a != 0 {
		t.Errorf("corner should be empty (outline doesn't reach), alpha %d", a)
	}

	loops, ok := CutContour(req)
	if !ok || len(loops) != 1 {
		t.Fatalf("want one cut loop, got %d (ok=%v)", len(loops), ok)
	}
	cx, cy := 10+50.0, 20+50.0
	for _, p := range loops[0] {
		if r := math.Hypot(p[0]-cx, p[1]-cy); math.Abs(r-32.4) > 0.8 {
			t.Fatalf("cut point at radius %.2f pt, want ≈32.4", r)
		}
	}
	if n := len(loops[0]); n < 16 || n > 400 {
		t.Errorf("contour has %d points; simplification looks off", n)
	}
	if _, ok := CutContour(Request{Source: disc(false), Cell: cell, PxPerPt: 2}); ok {
		t.Error("non-die-cut sticker reported a contour")
	}
}

func TestDieCutSmoothingBridgesGaps(t *testing.T) {
	// Two discs 6 px apart: with 2 pt outline they'd touch only narrowly;
	// smoothing must produce a single loop.
	img := image.NewNRGBA(image.Rect(0, 0, 120, 60))
	for y := 0; y < 60; y++ {
		for x := 0; x < 120; x++ {
			if math.Hypot(float64(x)-35, float64(y)-30) < 20 || math.Hypot(float64(x)-85, float64(y)-30) < 20 {
				copy(img.Pix[y*img.Stride+x*4:], []uint8{0, 0, 0, 255})
			}
		}
	}
	cell := layout.Cell{Rect: layout.Rect{W: 120, H: 60}, Shape: layout.ShapeRect}
	sep, _ := CutContour(Request{Source: img, Cell: cell, PxPerPt: 1, Transform: params.Values{"dieCut": true, "dieCutWidth": 1.0, "dieCutSmooth": 0.0, "fit": "stretch"}})
	joined, _ := CutContour(Request{Source: img, Cell: cell, PxPerPt: 1, Transform: params.Values{"dieCut": true, "dieCutWidth": 1.0, "dieCutSmooth": 8.0, "fit": "stretch"}})
	if len(sep) != 2 || len(joined) != 1 {
		t.Fatalf("separate=%d (want 2), smoothed=%d (want 1)", len(sep), len(joined))
	}
}
