package export

import (
	"fmt"
	"math"
	"strings"

	"sheetsmith/internal/layout"
)

// Pt is a point in page points (top-left origin).
type Pt = [2]float64

// Seg is a path segment ending at P: a line, or a cubic Bézier via C1, C2.
type Seg struct {
	Cubic  bool
	C1, C2 Pt
	P      Pt
}

// Subpath is a closed outline starting at Start.
type Subpath struct {
	Start Pt
	Segs  []Seg
}

// Path is a set of closed outlines: what a cutter follows.
type Path []Subpath

// CellPath is the cut line of a cell's shape, with exact curves.
func CellPath(c layout.Cell) Path {
	const k = 0.5522847498 // circle approximation constant
	r := c.Rect
	line := func(x, y float64) Seg { return Seg{P: Pt{x, y}} }
	curve := func(x1, y1, x2, y2, x, y float64) Seg {
		return Seg{Cubic: true, C1: Pt{x1, y1}, C2: Pt{x2, y2}, P: Pt{x, y}}
	}
	switch c.Shape {
	case layout.ShapeEllipse:
		cx, cy, rx, ry := r.X+r.W/2, r.Y+r.H/2, r.W/2, r.H/2
		return Path{{Start: Pt{cx + rx, cy}, Segs: []Seg{
			curve(cx+rx, cy+ry*k, cx+rx*k, cy+ry, cx, cy+ry),
			curve(cx-rx*k, cy+ry, cx-rx, cy+ry*k, cx-rx, cy),
			curve(cx-rx, cy-ry*k, cx-rx*k, cy-ry, cx, cy-ry),
			curve(cx+rx*k, cy-ry, cx+rx, cy-ry*k, cx+rx, cy),
		}}}
	case layout.ShapeRounded:
		x0, y0, x1, y1, rr := r.X, r.Y, r.X+r.W, r.Y+r.H, math.Min(c.Radius, math.Min(r.W, r.H)/2)
		return Path{{Start: Pt{x0 + rr, y0}, Segs: []Seg{
			line(x1-rr, y0), curve(x1-rr+rr*k, y0, x1, y0+rr-rr*k, x1, y0+rr),
			line(x1, y1-rr), curve(x1, y1-rr+rr*k, x1-rr+rr*k, y1, x1-rr, y1),
			line(x0+rr, y1), curve(x0+rr-rr*k, y1, x0, y1-rr+rr*k, x0, y1-rr),
			line(x0, y0+rr), curve(x0, y0+rr-rr*k, x0+rr-rr*k, y0, x0+rr, y0),
		}}}
	case layout.ShapeHexagon:
		pts := c.Points
		if pts == nil {
			pts = c.Polygon()
		}
		return PolyPath([][][2]float64{pts})
	}
	return Path{{Start: Pt{r.X, r.Y}, Segs: []Seg{line(r.X+r.W, r.Y), line(r.X+r.W, r.Y+r.H), line(r.X, r.Y+r.H), line(r.X, r.Y)}}}
}

// PolyPath builds a path from closed polygons (e.g. die-cut contours).
func PolyPath(polys [][][2]float64) Path {
	var p Path
	for _, poly := range polys {
		if len(poly) < 3 {
			continue
		}
		sp := Subpath{Start: poly[0]}
		for _, q := range poly[1:] {
			sp.Segs = append(sp.Segs, Seg{P: q})
		}
		sp.Segs = append(sp.Segs, Seg{P: poly[0]})
		p = append(p, sp)
	}
	return p
}

// Translate moves the path.
func (p Path) Translate(dx, dy float64) Path {
	mv := func(q Pt) Pt { return Pt{q[0] + dx, q[1] + dy} }
	out := make(Path, len(p))
	for i, sp := range p {
		ns := Subpath{Start: mv(sp.Start), Segs: make([]Seg, len(sp.Segs))}
		for j, s := range sp.Segs {
			ns.Segs[j] = Seg{Cubic: s.Cubic, C1: mv(s.C1), C2: mv(s.C2), P: mv(s.P)}
		}
		out[i] = ns
	}
	return out
}

// Flatten converts curves to polylines with at most tol points of error.
func (p Path) Flatten(tol float64) [][]Pt {
	var out [][]Pt
	for _, sp := range p {
		poly := []Pt{sp.Start}
		cur := sp.Start
		for _, s := range sp.Segs {
			if !s.Cubic {
				poly = append(poly, s.P)
			} else {
				// Subdivision count from the control polygon length.
				l := dist(cur, s.C1) + dist(s.C1, s.C2) + dist(s.C2, s.P)
				n := max(2, int(math.Ceil(math.Sqrt(l/tol))))
				for i := 1; i <= n; i++ {
					t := float64(i) / float64(n)
					mt := 1 - t
					a, b, c, d := mt*mt*mt, 3*mt*mt*t, 3*mt*t*t, t*t*t
					poly = append(poly, Pt{
						a*cur[0] + b*s.C1[0] + c*s.C2[0] + d*s.P[0],
						a*cur[1] + b*s.C1[1] + c*s.C2[1] + d*s.P[1],
					})
				}
			}
			cur = s.P
		}
		out = append(out, poly)
	}
	return out
}

// SVGData returns the path as an SVG "d" attribute.
func (p Path) SVGData() string {
	var b strings.Builder
	f := func(v float64) string { return trimNum(fmt.Sprintf("%.3f", v)) }
	for _, sp := range p {
		fmt.Fprintf(&b, "M%s %s", f(sp.Start[0]), f(sp.Start[1]))
		for _, s := range sp.Segs {
			if s.Cubic {
				fmt.Fprintf(&b, "C%s %s %s %s %s %s", f(s.C1[0]), f(s.C1[1]), f(s.C2[0]), f(s.C2[1]), f(s.P[0]), f(s.P[1]))
			} else {
				fmt.Fprintf(&b, "L%s %s", f(s.P[0]), f(s.P[1]))
			}
		}
		b.WriteString("Z")
	}
	return b.String()
}

func dist(a, b Pt) float64 { return math.Hypot(a[0]-b[0], a[1]-b[1]) }

func trimNum(s string) string {
	s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	if s == "-0" || s == "" {
		return "0"
	}
	return s
}

// cutPaths collects the cut outlines for a page: each sticker's own path
// (die-cut contour or cell shape) and, with all=true, empty cells too.
func cutPaths(pg Page, all bool, paths map[int]Path) []Path {
	var out []Path
	done := map[int]bool{}
	for _, it := range pg.Items {
		if p, ok := paths[it.Cell.Index]; ok {
			out = append(out, p)
		} else {
			out = append(out, CellPath(it.Cell))
		}
		done[it.Cell.Index] = true
	}
	if all {
		for _, c := range pg.Cells {
			if !done[c.Index] {
				out = append(out, CellPath(c))
			}
		}
	}
	return out
}
