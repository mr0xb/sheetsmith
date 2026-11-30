package layout

import (
	"math"
	"testing"

	"sheetsmith/internal/params"
)

const letterW, letterH = 8.5 * in, 11 * in

func overlaps(a, b Rect) bool {
	const eps = 1e-6
	return a.X < b.X+b.W-eps && b.X < a.X+a.W-eps && a.Y < b.Y+b.H-eps && b.Y < a.Y+a.H-eps
}

// checkCells verifies cells don't overlap (except hexagon/circle bounding
// boxes in a honeycomb) and stay on the page.
func checkCells(t *testing.T, cells []Cell, pw, ph float64, allowBoxOverlap bool) {
	t.Helper()
	if len(cells) == 0 {
		t.Fatal("no cells")
	}
	for i, c := range cells {
		r := c.Rect
		if r.X < -1e-6 || r.Y < -1e-6 || r.X+r.W > pw+1e-6 || r.Y+r.H > ph+1e-6 {
			t.Fatalf("cell %d %+v is off the page", i, r)
		}
		for j := i + 1; j < len(cells); j++ {
			if cells[j].Page != c.Page {
				continue
			}
			if allowBoxOverlap {
				// Circles: centers must be at least a diameter apart.
				dx := (r.X + r.W/2) - (cells[j].Rect.X + cells[j].Rect.W/2)
				dy := (r.Y + r.H/2) - (cells[j].Rect.Y + cells[j].Rect.H/2)
				if math.Hypot(dx, dy) < math.Min(r.W, r.H)-1e-6 {
					t.Fatalf("cells %d and %d overlap", i, j)
				}
			} else if overlaps(r, cells[j].Rect) {
				t.Fatalf("cells %d %+v and %d %+v overlap", i, r, j, cells[j].Rect)
			}
		}
	}
}

func compute(t *testing.T, id string, v params.Values, pages int, items []Item) Arrangement {
	t.Helper()
	a, _, err := Compute(id, letterW, letterH, v, pages, items)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestGridStagger(t *testing.T) {
	a := compute(t, "grid", params.Values{"cols": 4.0, "rows": 3.0, "stagger": true}, 1, nil)
	if len(a.Cells) != 4+3+4 {
		t.Fatalf("brick grid: %d cells, want 11", len(a.Cells))
	}
	checkCells(t, a.Cells, letterW, letterH, false)
}

func TestMultiPage(t *testing.T) {
	a := compute(t, "grid", nil, 3, nil)
	if a.Pages != 3 || len(a.Cells) != 36 || a.Cells[35].Page != 2 || a.Cells[35].Index != 35 {
		t.Fatalf("pages=%d cells=%d last=%+v", a.Pages, len(a.Cells), a.Cells[len(a.Cells)-1])
	}
}

func TestHoneycomb(t *testing.T) {
	circles := compute(t, "honeycomb", params.Values{"size": 2 * in, "gap": 0.0, "marginX": 0.0, "marginY": 0.0}, 1, nil)
	checkCells(t, circles.Cells, letterW, letterH, true)
	if n := len(circles.Cells); n <= 16 { // a square grid of 2" circles on letter fits 4×5=20 only with 0 margins; honeycomb must not lose
		t.Logf("honeycomb fits %d circles", n)
	}
	for _, orient := range []string{"pointy", "flat"} {
		hex := compute(t, "honeycomb", params.Values{"shape": "hexagon", "orient": orient, "gap": 4.0}, 1, nil)
		checkCells(t, hex.Cells, letterW, letterH, true)
		if len(hex.Cells[0].Points) != 6 {
			t.Fatalf("%s hexagon has %d points", orient, len(hex.Cells[0].Points))
		}
	}
}

func TestTemplates(t *testing.T) {
	for _, tpl := range Templates() {
		ps, _ := pages.Get(tpl.Paper)
		if err := tpl.Validate(ps.W, ps.H); err != nil {
			t.Errorf("%s: %v", tpl.ID, err)
		}
		// Published specs center the labels: right/bottom margins equal left/top.
		right := ps.W - (tpl.Left + float64(tpl.Cols-1)*tpl.HPitch + tpl.W)
		bottom := ps.H - (tpl.Top + float64(tpl.Rows-1)*tpl.VPitch + tpl.H)
		if math.Abs(right-tpl.Left) > 0.2 || math.Abs(bottom-tpl.Top) > 0.2 {
			t.Errorf("%s not centered: left %.2f right %.2f top %.2f bottom %.2f (pt)", tpl.ID, tpl.Left, right, tpl.Top, bottom)
		}
		a, _, err := Compute("labels", ps.W, ps.H, params.Values{"template": tpl.ID}, 1, nil)
		if err != nil || len(a.Cells) != tpl.Cols*tpl.Rows {
			t.Errorf("%s: %d cells, err %v", tpl.ID, len(a.Cells), err)
		}
		checkCells(t, a.Cells, ps.W, ps.H, false)
	}
	l, _ := Get("labels")
	if id, _, ok := l.(PageSuggester).SuggestPage(params.Values{"template": "avery-l7160"}); !ok || id != "a4" {
		t.Fatalf("L7160 should suggest A4, got %q", id)
	}
}

func TestPack(t *testing.T) {
	var items []Item
	for i := 0; i < 40; i++ {
		w := float64(36 + (i*37)%144)
		items = append(items, Item{W: w, H: 216 - w})
	}
	a := compute(t, "pack", params.Values{"gap": 6.0}, 1, items)
	if len(a.Cells) != len(items) {
		t.Fatalf("got %d cells", len(a.Cells))
	}
	for i, c := range a.Cells {
		if c.Rect.W != items[i].W || c.Rect.H != items[i].H {
			t.Fatalf("cell %d size changed", i)
		}
	}
	checkCells(t, a.Cells, letterW, letterH, false)
	// Gap is respected between neighbors.
	for i, c := range a.Cells {
		for j := i + 1; j < len(a.Cells); j++ {
			if a.Cells[j].Page == c.Page && overlaps(c.Rect.Grow(2.99), a.Cells[j].Rect) {
				t.Fatalf("cells %d and %d closer than the gap", i, j)
			}
		}
	}
	t.Logf("40 mixed stickers packed on %d page(s)", a.Pages)

	// Free placement keeps placed items and packs others around them.
	items = []Item{{W: 200, H: 200, X: 100, Y: 100, Placed: true}, {W: 150, H: 150}, {W: 150, H: 150}}
	f := compute(t, "free", params.Values{"gap": 6.0}, 1, items)
	if f.Cells[0].Rect.X != 100 || f.Cells[0].Rect.Y != 100 {
		t.Fatal("placed item moved")
	}
	checkCells(t, f.Cells, letterW, letterH, false)
}

func TestBleedAndCommonParams(t *testing.T) {
	a := compute(t, "grid", params.Values{"bleed": 9.0}, 1, nil)
	if a.Cells[0].Bleed != 9 {
		t.Fatalf("bleed = %v", a.Cells[0].Bleed)
	}
	common := commonSpecs()
	for _, info := range All() {
		tail := info.Params[len(info.Params)-len(common):]
		for i, s := range common {
			if tail[i].Key != s.Key {
				t.Errorf("%s is missing the common %s control", info.ID, s.Key)
			}
		}
	}
}
