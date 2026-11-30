package export

import (
	"math"

	"sheetsmith/internal/layout"
)

// The paper sizes and Print Then Cut areas live in the layout package
// (layout/cricut.go), which also fits layouts to them.
type CricutPaper = layout.CricutPaper

// CricutLegacyKey is the "cricutArea" option value for the older, smaller limit.
const CricutLegacyKey = layout.CricutLegacyKey

// CricutArea returns the largest Print Then Cut image for a page size; see
// layout.CricutArea.
func CricutArea(pageW, pageH float64, legacy bool) (CricutPaper, bool) {
	return layout.CricutArea(pageW, pageH, legacy)
}

// CricutFit checks that sticker rects (cut line plus bleed, page points)
// fit inside a w×h print-then-cut area. It returns their bounding box, the
// area centered on it, and whether everything fits. With no rects it fits.
func CricutFit(rects []layout.Rect, w, h float64) (content, area layout.Rect, fits bool) {
	if len(rects) == 0 {
		return layout.Rect{}, layout.Rect{W: w, H: h}, true
	}
	x0, y0, x1, y1 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, r := range rects {
		x0, y0 = math.Min(x0, r.X), math.Min(y0, r.Y)
		x1, y1 = math.Max(x1, r.X+r.W), math.Max(y1, r.Y+r.H)
	}
	content = layout.Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
	area = layout.Rect{X: x0 + (content.W-w)/2, Y: y0 + (content.H-h)/2, W: w, H: h}
	const tol = 0.5 // pt: rounding in layouts
	return content, area, content.W <= w+tol && content.H <= h+tol
}

// CricutGuideArea places the w×h area on a page for the canvas: centered
// on the stickers but kept on the paper (which still covers them when they
// fit), or centered on the paper when there are none.
func CricutGuideArea(pageW, pageH float64, rects []layout.Rect, w, h float64) (area layout.Rect, fits bool) {
	_, area, fits = CricutFit(rects, w, h)
	if len(rects) == 0 {
		area.X, area.Y = (pageW-w)/2, (pageH-h)/2
	}
	area.X = math.Max(0, math.Min(area.X, pageW-w))
	area.Y = math.Max(0, math.Min(area.Y, pageH-h))
	return area, fits
}
