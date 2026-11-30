package layout

import (
	"encoding/binary"
	"hash/fnv"
	"math"
	"sync"

	"sheetsmith/internal/params"
)

// Cricut Print Then Cut. A Cricut only cuts sheets that Cricut Design Space
// printed itself, with its own registration marks, so Sheetsmith can't print
// for it. Instead the Cricut exporter (export/cricut_export.go) writes a PNG that
// Design Space uploads as a Print Then Cut image: Design Space cuts along the
// edge of its opaque pixels, so each sticker is made opaque exactly inside
// its cut line. This file holds the paper sizes and the largest image Design
// Space will print and cut on each.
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

var cricutPapers = []CricutPaper{
	{"Letter", 8.5 * in, 11 * in, 7.44 * in, 9.94 * in},
	{"A4", 210 * mm, 297 * mm, 7.2 * in, 10.62 * in},
	{"Legal", 8.5 * in, 14 * in, 7.44 * in, 12.94 * in},
	{"Tabloid", 11 * in, 17 * in, 9.94 * in, 15.94 * in},
	{"A3", 297 * mm, 420 * mm, 10.64 * in, 15.44 * in},
}

// Legacy Design Space limit (Letter and A4 only).
const cricutLegacyW, cricutLegacyH = 6.75 * in, 9.25 * in

// CricutLegacyKey is the "cricutArea" value (a layout option and a Cricut
// export option) for the older, smaller limit.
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

// Fitting layouts to the area: every layout has a "cricut" option (see
// commonSpecs). With it on, slot layouts keep only the cells of each page
// that fit in the area together, and item layouts pack inside the area
// centered on the page, so stickers that don't fit go on more pages.

func cricutSpecs() []params.Spec {
	return []params.Spec{
		params.Toggle("cricut", "Fit Cricut Print Then Cut area", false).WithGroup("Cutting").
			WithHelp("Places stickers only inside the area Cricut Design Space can print and cut, and shows that area on each page. Stickers that don't fit go on more pages."),
		params.Select("cricutArea", "Print Then Cut area", "current",
			params.Opt("current", "Current Design Space (7.44 × 9.94 in on Letter)"),
			params.Opt(CricutLegacyKey, "Older Design Space (6.75 × 9.25 in)"),
		).WithGroup("Cutting").ShownWhen("cricut", "true").
			WithHelp("Design Space's limit depends on its version, the paper and the machine: pick the smaller area if Design Space shrinks your image."),
	}
}

// cricutLimit returns the Print Then Cut area's size when the layout values
// ask to fit it and the paper has one.
func cricutLimit(pageW, pageH float64, v params.Values) (w, h float64, ok bool) {
	if !v.Bool("cricut", false) {
		return 0, 0, false
	}
	p, ok := CricutArea(pageW, pageH, v.String("cricutArea", "current") == CricutLegacyKey)
	return p.MaxW, p.MaxH, ok
}

// cricutTol allows for rounding in layouts (as export.CricutFit does).
const cricutTol = 0.5

// fitCricut returns the indices of the cells of one page that fit together
// in a w×h area, placed to hold as many as possible (on a tie, the most
// central group). When not even one cell fits, all are kept: the canvas
// guide flags it.
func fitCricut(cells []Cell, pageW, pageH, w, h float64) []int {
	var xs, ys []float64
	seenX, seenY := map[float64]bool{}, map[float64]bool{}
	for _, c := range cells {
		if !seenX[c.Rect.X] {
			seenX[c.Rect.X] = true
			xs = append(xs, c.Rect.X)
		}
		if !seenY[c.Rect.Y] {
			seenY[c.Rect.Y] = true
			ys = append(ys, c.Rect.Y)
		}
	}
	var best []int
	bestDist := math.Inf(1)
	cur := make([]int, 0, len(cells))
	for _, x := range xs {
		for _, y := range ys {
			cur = cur[:0]
			x0, y0, x1, y1 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
			for i, c := range cells {
				r := c.Rect
				if r.X >= x-cricutTol && r.Y >= y-cricutTol && r.X+r.W <= x+w+cricutTol && r.Y+r.H <= y+h+cricutTol {
					cur = append(cur, i)
					x0, y0 = math.Min(x0, r.X), math.Min(y0, r.Y)
					x1, y1 = math.Max(x1, r.X+r.W), math.Max(y1, r.Y+r.H)
				}
			}
			if len(cur) == 0 || len(cur) < len(best) {
				continue
			}
			d := math.Hypot((x0+x1-pageW)/2, (y0+y1-pageH)/2)
			if len(cur) > len(best) || d < bestDist-1e-6 {
				best, bestDist = append(best[:0:0], cur...), d
			}
		}
	}
	if best == nil {
		best = make([]int, len(cells))
		for i := range best {
			best[i] = i
		}
	}
	return best
}

// cricutRect is the area centered on the page, when fitting it.
func cricutRect(pageW, pageH float64, v params.Values) (Rect, bool) {
	w, h, ok := cricutLimit(pageW, pageH, v)
	return Rect{(pageW - w) / 2, (pageH - h) / 2, w, h}, ok
}

// fitCricut searches every placement of the area, which takes milliseconds
// on large grids, and layouts are computed for every preview: which cells
// were kept is remembered per cell geometry and area.
var cricutCache = struct {
	sync.Mutex
	m map[uint64][]int
}{m: map[uint64][]int{}}

func fitCricutCached(cells []Cell, pageW, pageH, w, h float64) []Cell {
	hs := fnv.New64a()
	put := func(f float64) { _ = binary.Write(hs, binary.LittleEndian, f) }
	for _, f := range []float64{pageW, pageH, w, h} {
		put(f)
	}
	for _, c := range cells {
		put(c.Rect.X)
		put(c.Rect.Y)
		put(c.Rect.W)
		put(c.Rect.H)
	}
	key := hs.Sum64()
	cricutCache.Lock()
	keep, ok := cricutCache.m[key]
	cricutCache.Unlock()
	if !ok {
		keep = fitCricut(cells, pageW, pageH, w, h)
		cricutCache.Lock()
		if len(cricutCache.m) >= 32 {
			clear(cricutCache.m)
		}
		cricutCache.m[key] = keep
		cricutCache.Unlock()
	}
	out := make([]Cell, len(keep))
	for i, k := range keep {
		out[i] = cells[k]
	}
	return out
}
