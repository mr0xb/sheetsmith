package layout

import "math"

// Auto-pack with rotation: stickers may be turned a quarter turn when that
// fits more of them on a page.

// turnMode says when maxRects may turn an item.
type turnMode int

const (
	turnNever    turnMode = iota
	turnBestFit           // whichever orientation fits its free space best
	turnIfNeeded          // only when it doesn't fit upright on that page
)

// turnPenalty (points) is how much tighter a turned placement must fit
// its free space before maxRects prefers it over an upright one.
const turnPenalty = 0.5

// PackRotating packs like Pack but may turn items a quarter turn
// (Placement.Rotated, footprint W/H swapped). It packs four ways (all
// upright; turning an item only when it no longer fits upright on a page;
// whichever orientation fits best per item; every non-square item turned)
// and keeps the one with the fewest pages. Ties go to the fewest turned
// stickers, so all-upright wins unless turning saves a page (or an item
// only fits turned). Turned stickers that would also fit upright where
// they are are turned back. The result is deterministic.
func PackRotating(area Rect, gap float64, items []Item) []Placement {
	best := maxRects(area, gap, items, nil, turnNever)
	bestCost := packCostOf(best)
	consider := func(p []Placement) {
		straighten(area, gap, p)
		if c := packCostOf(p); c.less(bestCost) {
			best, bestCost = p, c
		}
	}

	consider(maxRects(area, gap, items, nil, turnIfNeeded))
	consider(maxRects(area, gap, items, nil, turnBestFit))

	turned := make([]Item, len(items))
	for i, it := range items {
		turned[i] = it
		turned[i].W, turned[i].H = it.H, it.W
	}
	all := maxRects(area, gap, turned, nil, turnNever)
	for i := range all {
		all[i].Rotated = items[i].W != items[i].H
	}
	consider(all)
	return best
}

// packCost ranks packings: fewer pages, then fewer turned stickers.
type packCost struct {
	pages   int
	bottom  float64 // lowest sticker edge on the last page
	rotated int
}

func packCostOf(ps []Placement) packCost {
	var c packCost
	for _, p := range ps {
		c.pages = max(c.pages, p.Page+1)
	}
	for _, p := range ps {
		if p.Page == c.pages-1 {
			c.bottom = math.Max(c.bottom, p.Y+p.H)
		}
		if p.Rotated {
			c.rotated++
		}
	}
	return c
}

func (a packCost) less(b packCost) bool {
	if a.pages != b.pages {
		return a.pages < b.pages
	}
	return a.rotated < b.rotated
}

// straighten turns rotated placements back upright, in place, wherever the
// upright footprint (same top-left corner) stays inside the area, keeps the
// gap to every other sticker and doesn't make the last page any longer.
func straighten(area Rect, gap float64, ps []Placement) {
	last := packCostOf(ps)
	for i := range ps {
		p := ps[i]
		if !p.Rotated {
			continue
		}
		up := Rect{p.X, p.Y, p.H, p.W}
		if up.X+up.W > area.X+area.W+1e-6 || up.Y+up.H > area.Y+area.H+1e-6 {
			continue
		}
		if p.Page == last.pages-1 && up.Y+up.H > last.bottom+1e-6 {
			continue
		}
		free := true
		for j, o := range ps {
			if j != i && o.Page == p.Page && closer(up, Rect{o.X, o.Y, o.W, o.H}, gap) {
				free = false
				break
			}
		}
		if free {
			ps[i] = Placement{Page: p.Page, X: up.X, Y: up.Y, W: up.W, H: up.H}
		}
	}
}

// closer reports whether a and b are less than gap apart (overlapping
// counts), i.e. whether a grown by gap on its right/bottom (the way the
// packer reserves space) intersects b or vice versa.
func closer(a, b Rect, gap float64) bool {
	const eps = 1e-6
	return a.X < b.X+b.W+gap-eps && b.X < a.X+a.W+gap-eps &&
		a.Y < b.Y+b.H+gap-eps && b.Y < a.Y+a.H+gap-eps
}
