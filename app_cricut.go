package main

import (
	"sheetsmith/internal/export"
	"sheetsmith/internal/layout"
)

// CricutGuide is Cricut's Print Then Cut area on each page of the current
// sheet, which the canvas draws while the Cricut Print Then Cut export is
// the chosen format. The export itself warns with the same check, measured
// on the exact cut lines (die-cut outlines can be a little smaller).
type CricutGuide struct {
	Supported bool               `json:"supported"` // false: Design Space doesn't offer this paper
	Paper     export.CricutPaper `json:"paper"`
	Pages     []CricutGuidePage  `json:"pages"`
}

// CricutGuidePage is one page's area, centered on its stickers.
type CricutGuidePage struct {
	Area layout.Rect `json:"area"` // page points
	Fits bool        `json:"fits"`
}

// CricutGuide checks the current sheet against the Print Then Cut area
// (legacy: the older 6.75 × 9.25 in limit).
func (a *App) CricutGuide(legacy bool) CricutGuide {
	v := a.ed.State()
	paper, ok := export.CricutArea(v.PageW, v.PageH, legacy)
	g := CricutGuide{Supported: ok, Paper: paper, Pages: []CricutGuidePage{}}
	if !ok {
		return g
	}
	rects := make([][]layout.Rect, v.Pages)
	for _, s := range v.Stickers {
		if !s.OnSheet {
			continue
		}
		c := v.Cells[s.Cell]
		if c.Page >= 0 && c.Page < v.Pages {
			rects[c.Page] = append(rects[c.Page], c.Rect) // no bleed: Design Space adds its own
		}
	}
	for _, rs := range rects {
		area, fits := export.CricutGuideArea(v.PageW, v.PageH, rs, paper.MaxW, paper.MaxH)
		g.Pages = append(g.Pages, CricutGuidePage{Area: area, Fits: fits})
	}
	return g
}
