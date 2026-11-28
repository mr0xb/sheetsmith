package export

import (
	"fmt"
	"math"
	"sort"

	"sheetsmith/internal/layout"
	"sheetsmith/internal/params"
)

// Marks returns filled black rectangles (page points) for the selected
// mark style, and warns when stickers sit where marks or the cutter's
// sensor need clear paper.
func Marks(job Job, page Page, v params.Values) []layout.Rect {
	switch v.String("marks", "none") {
	case "crop":
		return cropMarks(job.PageW, job.PageH, page.Cells)
	case "cricut":
		cricutWarn(job, page, v) // Design Space prints its own marks
		return nil
	case "silhouette":
		inset := v.Float("markInset", 10*mm)
		rects := silhouetteMarks(job.PageW, job.PageH, inset)
		// Keep a clear zone around marks so the optical sensor isn't confused.
		for _, it := range page.Items {
			r := it.Cell.Rect.Grow(it.Cell.Bleed)
			for _, m := range rects {
				if overlap(r, m.Grow(5*mm)) {
					job.warn(fmt.Sprintf("Some stickers are within 5 mm of a registration mark. Increase the page margins to at least %.2f in.", (inset+25*mm)/72))
					return rects
				}
			}
		}
		return rects
	}
	return nil
}

// silhouetteMarks draws Silhouette Studio's "Type 1" marks: a filled 5 mm
// square top-left, and 20 mm L-brackets top-right and bottom-left, 0.5 mm thick.
func silhouetteMarks(pw, ph, inset float64) []layout.Rect {
	const sq, length, thick = 5 * mm, 20 * mm, 0.5 * mm
	r, b := pw-inset, ph-inset
	return []layout.Rect{
		{X: inset, Y: inset, W: sq, H: sq},
		{X: r - length, Y: inset, W: length, H: thick}, // top-right: horizontal
		{X: r - thick, Y: inset, W: thick, H: length},  // top-right: vertical
		{X: inset, Y: b - length, W: thick, H: length}, // bottom-left: vertical
		{X: inset, Y: b - thick, W: length, H: thick},  // bottom-left: horizontal
	}
}

// cropMarks draws hairlines in the page margins lined up with every cell
// edge, so a stack of sheets can be cut on a guillotine or rotary trimmer.
func cropMarks(pw, ph float64, cells []layout.Cell) []layout.Rect {
	if len(cells) == 0 {
		return nil
	}
	const thick, gap, maxLen = 0.3, 4.0, 14.0 // pt; gap keeps marks off the artwork
	minX, minY, maxX, maxY := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	var xs, ys []float64
	for _, c := range cells {
		r := c.Rect
		minX, minY = math.Min(minX, r.X), math.Min(minY, r.Y)
		maxX, maxY = math.Max(maxX, r.X+r.W), math.Max(maxY, r.Y+r.H)
		xs = append(xs, r.X, r.X+r.W)
		ys = append(ys, r.Y, r.Y+r.H)
	}
	var out []layout.Rect
	// Short ticks just outside the artwork's bounding box, never longer
	// than maxLen and never past the paper edge.
	tick := func(space float64) float64 { return math.Min(maxLen, space-gap-2) }
	for _, x := range uniq(xs) {
		if l := tick(minY); l > 2 {
			out = append(out, layout.Rect{X: x - thick/2, Y: minY - gap - l, W: thick, H: l})
		}
		if l := tick(ph - maxY); l > 2 {
			out = append(out, layout.Rect{X: x - thick/2, Y: maxY + gap, W: thick, H: l})
		}
	}
	for _, y := range uniq(ys) {
		if l := tick(minX); l > 2 {
			out = append(out, layout.Rect{X: minX - gap - l, Y: y - thick/2, W: l, H: thick})
		}
		if l := tick(pw - maxX); l > 2 {
			out = append(out, layout.Rect{X: maxX + gap, Y: y - thick/2, W: l, H: thick})
		}
	}
	return out
}

func uniq(v []float64) []float64 {
	sort.Float64s(v)
	var out []float64
	for _, x := range v {
		if len(out) == 0 || x-out[len(out)-1] > 0.5 {
			out = append(out, x)
		}
	}
	return out
}

func overlap(a, b layout.Rect) bool {
	return a.X < b.X+b.W && b.X < a.X+a.W && a.Y < b.Y+b.H && b.Y < a.Y+a.H
}
