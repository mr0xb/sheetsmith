package render

import (
	"bytes"
	"image"
	"math"
	"testing"

	"sheetsmith/internal/layout"
	"sheetsmith/internal/params"
)

// cornerMarked is a 60×100 source: blue, with a red block in its top-left
// corner, so orientation is visible.
func cornerMarked() *image.NRGBA {
	img := solidRGBA(60, 100, 0, 0, 255)
	for y := 0; y < 20; y++ {
		for x := 0; x < 15; x++ {
			copy(img.Pix[y*img.Stride+x*4:], []uint8{255, 0, 0, 255})
		}
	}
	return img
}

// turned returns the footprint of an upright cell placed a quarter turn.
func turned(up layout.Cell) layout.Cell {
	r := up.Rect
	c := up
	c.Rect = layout.Rect{X: r.X + (r.W-r.H)/2, Y: r.Y + (r.H-r.W)/2, W: r.H, H: r.W}
	c.Rotated = true
	if c.Points != nil {
		c.Points = c.Polygon()
	}
	return c
}

func TestRotatedCellRendersTurned(t *testing.T) {
	tr := params.Values{"border": true, "borderColor": "#00ff00", "borderWidth": 3.0, "offsetX": 20.0, "rotation": 10.0}
	for _, shape := range []layout.Shape{layout.ShapeRect, layout.ShapeRounded, layout.ShapeEllipse, layout.ShapeHexagon} {
		t.Run(string(shape), func(t *testing.T) {
			up := layout.Cell{Rect: layout.Rect{X: 40, Y: 30, W: 60, H: 100}, Shape: shape, Radius: 12, Bleed: 5}
			up.Points = up.Polygon()
			rot := turned(up)
			if got := rot.Upright(); got.Rect != up.Rect {
				t.Fatalf("Upright() = %+v, want %+v", got.Rect, up.Rect)
			}
			a := RenderCell(Request{Source: cornerMarked(), Cell: up, PxPerPt: 2, Transform: tr})
			b := RenderCell(Request{Source: cornerMarked(), Cell: rot, PxPerPt: 2, Transform: tr})
			w, h := (Request{Cell: rot, PxPerPt: 2}).PixelSize()
			if b.Rect.Dx() != w || b.Rect.Dy() != h || w != a.Rect.Dy() || h != a.Rect.Dx() {
				t.Fatalf("rotated render is %v, want %dx%d (upright %v)", b.Rect, w, h, a.Rect)
			}
			// Pixel (x, y) of the upright render lands at (H-1-y, x).
			for y := 0; y < a.Rect.Dy(); y++ {
				for x := 0; x < a.Rect.Dx(); x++ {
					if at(a, x, y) != at(b, a.Rect.Dy()-1-y, x) {
						t.Fatalf("pixel (%d,%d) %v did not turn to (%d,%d) %v", x, y, at(a, x, y), a.Rect.Dy()-1-y, x, at(b, a.Rect.Dy()-1-y, x))
					}
				}
			}
		})
	}
	// Plain check of the direction: the source's top-left corner ends up
	// top-right (clockwise).
	up := layout.Cell{Rect: layout.Rect{W: 60, H: 100}, Shape: layout.ShapeRect}
	b := RenderCell(Request{Source: cornerMarked(), Cell: turned(up), PxPerPt: 1, Transform: params.Values{"fit": "stretch"}})
	if p := at(b, 95, 5); p[0] != 255 || p[2] != 0 {
		t.Errorf("top-right after turning = %v, want red", p)
	}
	if p := at(b, 5, 5); p[2] != 255 {
		t.Errorf("top-left after turning = %v, want blue", p)
	}
}

func TestRotatedDieCutContour(t *testing.T) {
	// A lopsided shape: a disc plus a bar to its right.
	src := disc(false)
	for y := 45; y < 55; y++ {
		for x := 75; x < 98; x++ {
			copy(src.Pix[y*src.Stride+x*4:], []uint8{20, 20, 220, 255})
		}
	}
	tr := params.Values{"dieCut": true, "dieCutWidth": 4.0, "dieCutSmooth": 0.0, "fit": "stretch"}
	up := layout.Cell{Rect: layout.Rect{X: 200, Y: 100, W: 100, H: 60}, Shape: layout.ShapeRect, Bleed: 3}
	rot := turned(up)
	la, _ := CutContour(Request{Source: src, Cell: up, PxPerPt: 2, Transform: tr})
	lb, ok := CutContour(Request{Source: src, Cell: rot, PxPerPt: 2, Transform: tr})
	if !ok || len(la) == 0 || len(la) != len(lb) {
		t.Fatalf("contours: upright %d loops, rotated %d (ok %v)", len(la), len(lb), ok)
	}
	// Every rotated vertex is an upright vertex turned clockwise about the
	// cell center: (x, y) -> (cx - (y - cy), cy + (x - cx)).
	// Simplification may keep different vertices, so compare against the
	// turned upright outline's edges.
	cx, cy := up.Rect.X+up.Rect.W/2, up.Rect.Y+up.Rect.H/2
	var want [][2][2]float64 // edges
	for _, loop := range la {
		for i := range loop {
			a, b := loop[i], loop[(i+1)%len(loop)]
			want = append(want, [2][2]float64{{cx - (a[1] - cy), cy + (a[0] - cx)}, {cx - (b[1] - cy), cy + (b[0] - cx)}})
		}
	}
	edgeDist := func(p [2]float64, s [2][2]float64) float64 {
		ex, ey := s[1][0]-s[0][0], s[1][1]-s[0][1]
		wx, wy := p[0]-s[0][0], p[1]-s[0][1]
		t := 0.0
		if l := ex*ex + ey*ey; l > 0 {
			t = math.Max(0, math.Min(1, (wx*ex+wy*ey)/l))
		}
		return math.Hypot(wx-ex*t, wy-ey*t)
	}
	n := 0
	for _, loop := range lb {
		for _, p := range loop {
			n++
			best := math.Inf(1)
			for _, s := range want {
				best = math.Min(best, edgeDist(p, s))
			}
			if best > 0.25 { // half a trace pixel
				t.Fatalf("rotated contour point %v is %.2f pt from the turned upright contour", p, best)
			}
			if p[0] < rot.Rect.X-rot.Bleed || p[0] > rot.Rect.X+rot.Rect.W+rot.Bleed || p[1] < rot.Rect.Y-rot.Bleed || p[1] > rot.Rect.Y+rot.Rect.H+rot.Bleed {
				t.Fatalf("contour point %v outside the footprint %+v", p, rot.Rect)
			}
		}
	}
	if n == 0 {
		t.Fatal("empty contour")
	}
}

func TestRotateHelpers(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 3, 2))
	for i := range img.Pix {
		img.Pix[i] = uint8(i)
	}
	r := rotateCW(rotateCW(rotateCW(rotateCW(img))))
	if !bytes.Equal(r.Pix, img.Pix) || r.Rect != img.Rect {
		t.Fatal("four quarter turns should be the identity")
	}
	cov := []float32{1, 2, 3, 4, 5, 6} // 3×2
	got := rotateCoverageCW(cov, 3, 2) // 2×3
	want := []float32{4, 1, 5, 2, 6, 3}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("coverage turned = %v, want %v", got, want)
		}
	}
	if rotateCoverageCW(nil, 3, 2) != nil {
		t.Fatal("nil coverage")
	}
}
