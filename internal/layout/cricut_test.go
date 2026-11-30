package layout

import (
	"math"
	"testing"

	"sheetsmith/internal/params"
)

func TestCricutAreasLeaveMarginsForMarks(t *testing.T) {
	// Every current area is the paper less ~0.5 in per side (room for the marks).
	for _, p := range cricutPapers {
		mx, my := (p.PaperW-p.MaxW)/2/72, (p.PaperH-p.MaxH)/2/72
		if mx < 0.5 || mx > 0.56 || my < 0.5 || my > 0.56 {
			t.Errorf("%s: margins %.3f × %.3f in", p.Name, mx, my)
		}
	}
}

// within reports whether rects fit together in a w×h area.
func within(rs []Rect, w, h float64) bool {
	x0, y0, x1, y1 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, r := range rs {
		x0, y0 = math.Min(x0, r.X), math.Min(y0, r.Y)
		x1, y1 = math.Max(x1, r.X+r.W), math.Max(y1, r.Y+r.H)
	}
	return x1-x0 <= w+cricutTol && y1-y0 <= h+cricutTol
}

func TestCricutFitSlotLayouts(t *testing.T) {
	const pw, ph = 8.5 * in, 11 * in
	for _, tc := range []struct {
		id     string
		v      params.Values
		legacy bool
	}{
		{"grid", params.Values{}, false},
		{"grid", params.Values{"cols": 7.0, "rows": 8.0}, false},
		{"grid", params.Values{"cols": 7.0, "rows": 8.0}, true},
		{"honeycomb", params.Values{}, false},
	} {
		off, _, err := Compute(tc.id, pw, ph, tc.v, 1, nil)
		if err != nil {
			t.Fatal(err)
		}
		v := tc.v.Clone()
		v["cricut"] = true
		if tc.legacy {
			v["cricutArea"] = CricutLegacyKey
		}
		on, _, _ := Compute(tc.id, pw, ph, v, 2, nil)
		area, _ := CricutArea(pw, ph, tc.legacy)
		if on.PerPage == 0 || on.PerPage > off.PerPage || len(on.Cells) != 2*on.PerPage {
			t.Errorf("%s %v: %d per page with the area, %d without", tc.id, tc.v, on.PerPage, off.PerPage)
		}
		for p := 0; p < 2; p++ {
			var rs []Rect
			for _, c := range on.Cells {
				if c.Page == p {
					rs = append(rs, c.Rect)
				}
			}
			if !within(rs, area.MaxW, area.MaxH) {
				t.Errorf("%s %v: page %d's cells don't fit %v × %v", tc.id, tc.v, p, area.MaxW, area.MaxH)
			}
		}
	}
}

func TestCricutFitPack(t *testing.T) {
	const pw, ph = 8.5 * in, 11 * in
	items := make([]Item, 40)
	for i := range items {
		items[i] = Item{W: 2 * in, H: 1.5 * in}
	}
	for _, id := range []string{"pack", "free"} {
		a, _, _ := Compute(id, pw, ph, params.Values{"cricut": true}, 1, items)
		area, _ := CricutArea(pw, ph, false)
		byPage := map[int][]Rect{}
		for _, c := range a.Cells {
			byPage[c.Page] = append(byPage[c.Page], c.Rect)
		}
		for p, rs := range byPage {
			if !within(rs, area.MaxW, area.MaxH) {
				t.Errorf("%s: page %d doesn't fit the area", id, p)
			}
		}
		if a.Pages < 2 {
			t.Errorf("%s: 40 stickers on %d page", id, a.Pages)
		}
	}
}
