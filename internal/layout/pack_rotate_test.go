package layout

import (
	"fmt"
	"hash/fnv"
	"math"
	"reflect"
	"testing"

	"sheetsmith/internal/params"
)

// checkPacked verifies item cells: on the page, inside the margins, at
// least gap apart, and each the item's size (swapped when rotated).
func checkPacked(t *testing.T, cells []Cell, items []Item, v params.Values) {
	t.Helper()
	checkCells(t, cells, letterW, letterH, false)
	gap := v.Float("gap", 0)
	area := printable(letterW, letterH, v)
	for i, c := range cells {
		w, h := items[i].W, items[i].H
		if c.Rotated {
			w, h = h, w
		}
		if c.Rect.W != w || c.Rect.H != h {
			t.Fatalf("cell %d is %vx%v, want %vx%v (rotated %v)", i, c.Rect.W, c.Rect.H, w, h, c.Rotated)
		}
		if c.Rotated && items[i].W == items[i].H {
			t.Fatalf("cell %d: square sticker rotated", i)
		}
		if fits := w <= area.W && h <= area.H; fits && (c.Rect.X < area.X-1e-6 || c.Rect.Y < area.Y-1e-6 ||
			c.Rect.X+c.Rect.W > area.X+area.W+1e-6 || c.Rect.Y+c.Rect.H > area.Y+area.H+1e-6) {
			t.Fatalf("cell %d %+v is outside the margins %+v", i, c.Rect, area)
		}
		for j := i + 1; j < len(cells); j++ {
			if cells[j].Page == c.Page && closer(c.Rect, cells[j].Rect, gap-0.01) {
				t.Fatalf("cells %d %+v and %d %+v closer than the gap %v", i, c.Rect, j, cells[j].Rect, gap)
			}
		}
	}
}

func perPage(cells []Cell) []int {
	var n []int
	for _, c := range cells {
		for len(n) <= c.Page {
			n = append(n, 0)
		}
		n[c.Page]++
	}
	return n
}

func TestPackRotationFitsMore(t *testing.T) {
	// 2.5" × 3.75" portrait stickers on Letter with the default margins
	// and gap: three columns of two upright (6 per page), but two more fit
	// turned underneath them.
	var items []Item
	for i := 0; i < 16; i++ {
		items = append(items, Item{W: 2.5 * in, H: 3.75 * in})
	}
	off := compute(t, "pack", nil, 1, items)
	on := compute(t, "pack", params.Values{"rotate": true}, 1, items)
	checkPacked(t, off.Cells, items, params.Values{"gap": 0.125 * in, "marginX": 0.25 * in, "marginY": 0.25 * in})
	checkPacked(t, on.Cells, items, params.Values{"gap": 0.125 * in, "marginX": 0.25 * in, "marginY": 0.25 * in})
	t.Logf("upright: %v per page; with rotation: %v", perPage(off.Cells), perPage(on.Cells))
	if perPage(off.Cells)[0] != 6 {
		t.Fatalf("upright fits %d on the first page, want 6", perPage(off.Cells)[0])
	}
	if got := perPage(on.Cells)[0]; got < 8 {
		t.Fatalf("with rotation the first page holds %d, want at least 8", got)
	}
	if on.Pages >= off.Pages {
		t.Fatalf("rotation should save paper: %d pages vs %d upright", on.Pages, off.Pages)
	}
	for _, c := range off.Cells {
		if c.Rotated {
			t.Fatal("rotated a sticker with rotation off")
		}
	}
}

func TestPackRotationTooBigUpright(t *testing.T) {
	// 10" wide doesn't fit across Letter portrait, but fits turned.
	items := []Item{{W: 10 * in, H: 3 * in}, {W: 10 * in, H: 3 * in}}
	v := params.Values{"rotate": true}
	a := compute(t, "pack", v, 1, items)
	if a.Pages != 1 || !a.Cells[0].Rotated || !a.Cells[1].Rotated {
		t.Fatalf("expected both turned on one page, got %d pages, %+v", a.Pages, a.Cells)
	}
	checkPacked(t, a.Cells, items, params.Values{"gap": 0.125 * in, "marginX": 0.25 * in, "marginY": 0.25 * in})
}

func TestPackRotationOnlyWhenItHelps(t *testing.T) {
	// Trading cards fit 3×3 upright; turning them would fit only 8.
	var items []Item
	for i := 0; i < 9; i++ {
		items = append(items, Item{W: 2.5 * in, H: 3.5 * in})
	}
	v := params.Values{"rotate": true, "gap": 0.0}
	a := compute(t, "pack", v, 1, items)
	for i, c := range a.Cells {
		if c.Rotated {
			t.Fatalf("card %d turned although upright already fits all", i)
		}
	}
	if a.Pages != 1 {
		t.Fatalf("%d pages", a.Pages)
	}
	// A lone sticker stays upright.
	if a := compute(t, "pack", v, 1, []Item{{W: 100, H: 300}}); a.Cells[0].Rotated {
		t.Fatal("single sticker turned")
	}
}

// mixedItems is a deterministic set of varied sizes and aspect ratios.
func mixedItems(n int, seed uint32) []Item {
	var items []Item
	for i := 0; i < n; i++ {
		seed = seed*1664525 + 1013904223
		w := 36 + float64(seed>>8%360)
		seed = seed*1664525 + 1013904223
		h := 36 + float64(seed>>8%360)
		if i%7 == 0 {
			h = w // some squares
		}
		items = append(items, Item{W: w, H: h})
	}
	return items
}

func TestPackRotationNeverWorse(t *testing.T) {
	pagesOff, pagesOn := 0, 0
	defer func() { t.Logf("mixed sets: %d pages upright, %d with rotation", pagesOff, pagesOn) }()
	for seed := uint32(1); seed <= 40; seed++ {
		for _, gap := range []float64{0, 9} {
			items := mixedItems(10+int(seed%30), seed)
			v := params.Values{"gap": gap}
			off := compute(t, "pack", v, 1, items)
			v["rotate"] = true
			on := compute(t, "pack", v, 1, items)
			checkPacked(t, on.Cells, items, params.Values{"gap": gap, "marginX": 0.25 * in, "marginY": 0.25 * in})
			pagesOff, pagesOn = pagesOff+off.Pages, pagesOn+on.Pages
			if on.Pages > off.Pages {
				t.Fatalf("seed %d gap %v: rotation used %d pages, upright %d", seed, gap, on.Pages, off.Pages)
			}
			// Deterministic: the same input packs the same way.
			again := compute(t, "pack", v, 1, items)
			if !reflect.DeepEqual(on.Cells, again.Cells) {
				t.Fatalf("seed %d: packing is not deterministic", seed)
			}
		}
	}
}

// TestPackUnchangedWithoutRotation pins the auto-pack result for a fixed
// set: projects that don't turn rotation on must lay out exactly as before
// (fingerprints recorded before rotation was added).
func TestPackUnchangedWithoutRotation(t *testing.T) {
	want := map[float64]string{0: "fc500242f2362b34", 6: "8ac78a723433ba6d"}
	for _, gap := range []float64{0, 6} {
		var items []Item
		for i := 0; i < 60; i++ {
			w := float64(36 + (i*37)%144)
			items = append(items, Item{W: w, H: 216 - w + float64(i%5)*7})
		}
		for _, v := range []params.Values{{"gap": gap}, {"gap": gap, "rotate": false}} {
			a := compute(t, "pack", v, 1, items)
			h := fnv.New64a()
			for _, c := range a.Cells {
				fmt.Fprintf(h, "%d %.4f %.4f %.4f %.4f|", c.Page, c.Rect.X, c.Rect.Y, c.Rect.W, c.Rect.H)
				if c.Rotated {
					t.Fatal("rotated without the option")
				}
			}
			if got := fmt.Sprintf("%x", h.Sum64()); got != want[gap] {
				t.Errorf("gap %v: layout changed (fingerprint %s, want %s)", gap, got, want[gap])
			}
		}
	}
}

func TestUpright(t *testing.T) {
	c := Cell{Rect: Rect{10, 20, 300, 100}, Shape: ShapeHexagon, Rotated: true}
	c.Points = c.Polygon()
	u := c.Upright()
	if u.Rotated || u.Rect != (Rect{110, -80, 100, 300}) {
		t.Fatalf("upright = %+v", u)
	}
	// Same center.
	if u.Rect.X+u.Rect.W/2 != c.Rect.X+c.Rect.W/2 || u.Rect.Y+u.Rect.H/2 != c.Rect.Y+c.Rect.H/2 {
		t.Fatal("upright moved the center")
	}
	// The footprint's hexagon is the upright hexagon turned clockwise
	// about the center: (x, y) -> (cx - (y - cy), cy + (x - cx)).
	cx, cy := c.Rect.X+c.Rect.W/2, c.Rect.Y+c.Rect.H/2
	for _, p := range u.Points {
		q := [2]float64{cx - (p[1] - cy), cy + (p[0] - cx)}
		found := false
		for _, f := range c.Points {
			if math.Hypot(f[0]-q[0], f[1]-q[1]) < 1e-9 {
				found = true
			}
		}
		if !found {
			t.Fatalf("turned upright vertex %v is not a footprint vertex %v", q, c.Points)
		}
	}
	plain := Cell{Rect: Rect{1, 2, 3, 4}}
	if !reflect.DeepEqual(plain.Upright(), plain) {
		t.Fatal("unrotated cell changed")
	}
}

func BenchmarkPackRotating(b *testing.B) {
	items := mixedItems(200, 7)
	area := printable(letterW, letterH, params.Values{"marginX": 18.0, "marginY": 18.0})
	for b.Loop() {
		PackRotating(area, 9, items)
	}
}
