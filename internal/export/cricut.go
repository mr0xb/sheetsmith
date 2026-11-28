package export

import (
	"fmt"
	"math"

	"sheetsmith/internal/layout"
	"sheetsmith/internal/params"
)

// Cricut Print Then Cut. Design Space prints the image itself, with its
// own registration marks around it, so Sheetsmith draws no marks; it only
// checks that each page's stickers fit inside the largest image Design
// Space will print and cut on that paper.
//
// Limits for Explore, Maker and Venture machines in current Design Space
// (since the 2023 7.x update that moved the marks closer to the edge), as
// listed by Cricut Help Center, "How large can I Print Then Cut?",
// https://help.cricut.com/hc/en-us/articles/360009429814 (edited
// 2026-08-19; checked 2026-11-28 through search results, as the page
// refuses automated fetches): Letter 7.44 × 9.94 in, A4 7.2 × 10.62 in,
// A3 10.64 × 15.44 in. Legal 7.44 × 12.94 in and Tabloid 9.94 × 15.94 in
// are from https://www.thecountrychiccottage.net/cricut-print-then-cut-sizes/
// (2023), which gives the same Letter/A4/A3 figures; every size is the
// paper less about 0.53 in on each side. Before that update the limit was 6.75 ×
// 9.25 in on Letter and A4 (cricut.com/blog/gb/?p=206443, 2021); it is kept
// as a conservative option for older Design Space versions and machines
// (e.g. Cricut Joy Xtra, whose area differs).

// CricutPaper is a paper size Design Space offers for Print Then Cut, with
// its maximum print-then-cut image size. All sizes are in points, portrait.
type CricutPaper struct {
	Name   string  `json:"name"`
	PaperW float64 `json:"paperW"`
	PaperH float64 `json:"paperH"`
	MaxW   float64 `json:"maxW"`
	MaxH   float64 `json:"maxH"`
}

const inch = 72.0

var cricutPapers = []CricutPaper{
	{"Letter", 8.5 * inch, 11 * inch, 7.44 * inch, 9.94 * inch},
	{"A4", 210 * mm, 297 * mm, 7.2 * inch, 10.62 * inch},
	{"Legal", 8.5 * inch, 14 * inch, 7.44 * inch, 12.94 * inch},
	{"Tabloid", 11 * inch, 17 * inch, 9.94 * inch, 15.94 * inch},
	{"A3", 297 * mm, 420 * mm, 10.64 * inch, 15.44 * inch},
}

// Legacy Design Space limit (Letter and A4 only).
const cricutLegacyW, cricutLegacyH = 6.75 * inch, 9.25 * inch

// CricutLegacyKey is the "cricutArea" option value for the older, smaller limit.
const CricutLegacyKey = "legacy"

// CricutArea returns the largest Print Then Cut image for a page size, in
// the page's orientation (landscape pages get a landscape area: rotate the
// image 90° in Design Space). ok is false for paper Design Space doesn't
// offer for Print Then Cut.
func CricutArea(pageW, pageH float64, legacy bool) (area CricutPaper, ok bool) {
	land := pageW > pageH
	w, h := pageW, pageH
	if land {
		w, h = h, w
	}
	for _, p := range cricutPapers {
		if math.Abs(p.PaperW-w) > 3 || math.Abs(p.PaperH-h) > 3 { // within ~1 mm
			continue
		}
		if legacy {
			if p.Name != "Letter" && p.Name != "A4" {
				return CricutPaper{}, false
			}
			p.MaxW, p.MaxH = cricutLegacyW, cricutLegacyH
		}
		if land {
			p.PaperW, p.PaperH, p.MaxW, p.MaxH = p.PaperH, p.PaperW, p.MaxH, p.MaxW
		}
		return p, true
	}
	return CricutPaper{}, false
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

// cricutWarn warns when a page's stickers don't fit the Print Then Cut area.
func cricutWarn(job Job, page Page, v params.Values) {
	legacy := v.String("cricutArea", "current") == CricutLegacyKey
	p, ok := CricutArea(job.PageW, job.PageH, legacy)
	if !ok {
		papers := "Letter, A4, Legal, Tabloid or A3"
		if legacy {
			papers = "Letter or A4"
		}
		job.warn(fmt.Sprintf("Cricut Print Then Cut needs %s paper; this page is %s × %s in.", papers, inches(job.PageW), inches(job.PageH)))
		return
	}
	rects := make([]layout.Rect, len(page.Items))
	for i, it := range page.Items {
		rects[i] = it.Cell.Rect.Grow(it.Cell.Bleed)
	}
	if c, _, fits := CricutFit(rects, p.MaxW, p.MaxH); !fits {
		job.warn(fmt.Sprintf("The stickers span %s × %s in, larger than Cricut's %s × %s in Print Then Cut area on %s. Design Space will shrink the image; move the stickers closer together or use fewer per page.",
			inches(c.W), inches(c.H), inches(p.MaxW), inches(p.MaxH), p.Name))
	}
}

// inches formats points as inches with up to two decimals.
func inches(pt float64) string { return trimNum(fmt.Sprintf("%.2f", pt/inch)) }

// cricutExporters offer the Cricut option: the images and the SVG (with
// artwork) that Design Space can upload. Not PDF or DXF, and so not Print.
var cricutExporters = map[string]bool{"png": true, "jpeg": true, "svg": true}
