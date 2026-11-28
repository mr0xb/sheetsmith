package export

import (
	"math"
	"testing"

	"sheetsmith/internal/layout"
)

// distToPolys is the distance from p to the nearest edge of the polylines.
func distToPolys(p Pt, polys [][]Pt) float64 {
	best := math.Inf(1)
	for _, poly := range polys {
		for i := 0; i+1 < len(poly); i++ {
			a, b := poly[i], poly[i+1]
			ex, ey := b[0]-a[0], b[1]-a[1]
			wx, wy := p[0]-a[0], p[1]-a[1]
			t := 0.0
			if l := ex*ex + ey*ey; l > 0 {
				t = math.Max(0, math.Min(1, (wx*ex+wy*ey)/l))
			}
			best = math.Min(best, math.Hypot(wx-ex*t, wy-ey*t))
		}
	}
	return best
}

// TestRotatedCellCutLine checks that the cut line drawn from a rotated
// cell's footprint is the upright sticker's cut line turned a quarter turn
// clockwise about its center, for every shape, so cut lines match the
// turned artwork.
func TestRotatedCellCutLine(t *testing.T) {
	for _, shape := range []layout.Shape{layout.ShapeRect, layout.ShapeRounded, layout.ShapeEllipse, layout.ShapeHexagon} {
		for _, size := range [][2]float64{{72, 180}, {200, 90}} {
			rot := layout.Cell{Rect: layout.Rect{X: 50, Y: 40, W: size[0], H: size[1]}, Shape: shape, Radius: 18, Rotated: true}
			rot.Points = rot.Polygon()
			up := rot.Upright()
			cx, cy := rot.Rect.X+rot.Rect.W/2, rot.Rect.Y+rot.Rect.H/2
			turn := func(p Pt) Pt { return Pt{cx - (p[1] - cy), cy + (p[0] - cx)} }

			footprint := CellPath(rot).Flatten(0.01)
			var turnedUp [][]Pt
			for _, poly := range CellPath(up).Flatten(0.01) {
				var tp []Pt
				for _, p := range poly {
					tp = append(tp, turn(p))
				}
				turnedUp = append(turnedUp, tp)
			}
			// Both outlines lie on each other (within the flattening error).
			for _, poly := range turnedUp {
				for _, p := range poly {
					if d := distToPolys(p, footprint); d > 0.05 {
						t.Fatalf("%s %v: turned upright point %v is %.3f pt off the footprint's cut line", shape, size, p, d)
					}
				}
			}
			for _, poly := range footprint {
				for _, p := range poly {
					if d := distToPolys(p, turnedUp); d > 0.05 {
						t.Fatalf("%s %v: footprint point %v is %.3f pt off the turned cut line", shape, size, p, d)
					}
				}
			}
		}
	}
}
