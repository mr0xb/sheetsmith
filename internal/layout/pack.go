package layout

import (
	"math"
	"sort"

	"sheetsmith/internal/params"
)

// Item layouts: every sticker has its own size (from its image's aspect
// ratio, or set by the user) instead of sharing one cell size.

func itemSpecs(arrangeHelp string) []params.Spec {
	return []params.Spec{
		params.Length("size", "Default sticker size", 18, 2000, 2*in).WithGroup("Stickers").
			WithHelp("Long edge for stickers you haven't resized. " + arrangeHelp),
		params.Length("gap", "Gap", 0, 144, 0.125*in).WithGroup("Stickers"),
		params.Select("shape", "Shape", string(ShapeRect), ShapeOptions...).WithGroup("Stickers"),
		params.Length("radius", "Corner radius", 0, 144, 0.125*in).WithGroup("Stickers").ShownWhen("shape", string(ShapeRounded)),
		params.Length("marginX", "Side margins", 0, 288, 0.25*in).WithGroup("Spacing"),
		params.Length("marginY", "Top / bottom margins", 0, 288, 0.25*in).WithGroup("Spacing"),
	}
}

type packLayout struct{}
type freeLayout struct{}

func init() {
	Register(40, packLayout{})
	Register(50, freeLayout{})
}

func (packLayout) Info() Info {
	specs := itemSpecs("Stickers are packed to use as little paper as possible; extra pages are added as needed.")
	specs = append(specs[:2:2], append([]params.Spec{
		params.Toggle("rotate", "Allow rotation", false).WithGroup("Stickers").
			WithHelp("Turns stickers a quarter turn when that fits more on a page and saves paper, or when a sticker only fits turned. The artwork turns with it; the Placement settings still apply to the sticker itself."),
	}, specs[2:]...)...)
	return Info{ID: "pack", Name: "Auto-pack (mixed sizes)", Arrange: ArrangePack, Params: specs}
}

func (freeLayout) Info() Info {
	return Info{ID: "free", Name: "Free placement", Arrange: ArrangeFree,
		Params: itemSpecs("Drag stickers anywhere; new ones are placed in free space.")}
}

func (packLayout) Cells(float64, float64, params.Values) []Cell { return nil }
func (freeLayout) Cells(float64, float64, params.Values) []Cell { return nil }

func (packLayout) DefaultSize(v params.Values) float64 { return v.Float("size", 2*in) }
func (freeLayout) DefaultSize(v params.Values) float64 { return v.Float("size", 2*in) }

func itemCell(r Rect, page int, v params.Values) Cell {
	c := Cell{Rect: r, Page: page, Shape: Shape(v.String("shape", string(ShapeRect)))}
	if c.Shape == ShapeRounded {
		c.Radius = v.Float("radius", 0)
	}
	return c
}

func printable(pw, ph float64, v params.Values) Rect {
	mx, my := v.Float("marginX", 0), v.Float("marginY", 0)
	r := Rect{mx, my, math.Max(1, pw-2*mx), math.Max(1, ph-2*my)}
	if c, ok := cricutRect(pw, ph, v); ok { // within the margins and the area
		x0, y0 := math.Max(r.X, c.X), math.Max(r.Y, c.Y)
		x1, y1 := math.Min(r.X+r.W, c.X+c.W), math.Min(r.Y+r.H, c.Y+c.H)
		r = Rect{x0, y0, math.Max(1, x1-x0), math.Max(1, y1-y0)}
	}
	return r
}

func (packLayout) ArrangeItems(pw, ph float64, v params.Values, items []Item) []Cell {
	area := printable(pw, ph, v)
	gap := v.Float("gap", 0)
	var pos []Placement
	if v.Bool("rotate", false) {
		pos = PackRotating(area, gap, items)
	} else {
		pos = Pack(area, gap, items, nil)
	}
	cells := make([]Cell, len(items))
	for i, p := range pos {
		cells[i] = itemCell(Rect{p.X, p.Y, p.W, p.H}, p.Page, v)
		cells[i].Rotated = p.Rotated
	}
	return cells
}

func (freeLayout) ArrangeItems(pw, ph float64, v params.Values, items []Item) []Cell {
	area := printable(pw, ph, v)
	gap := v.Float("gap", 0)
	cells := make([]Cell, len(items))
	var placed []Placement
	var todo []int
	for i, it := range items {
		if it.Placed {
			cells[i] = itemCell(Rect{it.X, it.Y, it.W, it.H}, max(0, it.Page), v)
			placed = append(placed, Placement{Page: max(0, it.Page), X: it.X, Y: it.Y, W: it.W, H: it.H})
		} else {
			todo = append(todo, i)
		}
	}
	if len(todo) > 0 {
		sub := make([]Item, len(todo))
		for j, i := range todo {
			sub[j] = items[i]
		}
		for j, p := range Pack(area, gap, sub, placed) {
			i := todo[j]
			cells[i] = itemCell(Rect{p.X, p.Y, items[i].W, items[i].H}, p.Page, v)
		}
	}
	return cells
}

// FreeSpot finds room for a w×h sticker on one page of the Free placement
// layout, around the rectangles already taken on that page. v are the
// layout's values. ok is false when the page has no room for it.
func FreeSpot(pageW, pageH float64, v params.Values, w, h float64, taken []Rect) (x, y float64, ok bool) {
	v = params.Normalize(Specs(freeLayout{}), v)
	obstacles := make([]Placement, len(taken))
	for i, r := range taken {
		obstacles[i] = Placement{X: r.X, Y: r.Y, W: r.W, H: r.H}
	}
	p := Pack(printable(pageW, pageH, v), v.Float("gap", 0), []Item{{W: w, H: h}}, obstacles)[0]
	return p.X, p.Y, p.Page == 0
}

// Placement is a packed rectangle. W/H are its footprint on the page:
// the item's size, swapped when Rotated.
type Placement struct {
	Page       int
	X, Y, W, H float64
	Rotated    bool // turned a quarter turn (PackRotating only)
}

// Pack places items (W/H) into `area` on as few pages as possible using
// MaxRects (best short side fit), largest items first. Obstacles are areas
// already taken. Results are returned in the items' original order.
func Pack(area Rect, gap float64, items []Item, obstacles []Placement) []Placement {
	return maxRects(area, gap, items, obstacles, turnNever)
}

// maxRects is Pack; turn says whether and when an item may be placed
// turned a quarter turn instead (see PackRotating).
func maxRects(area Rect, gap float64, items []Item, obstacles []Placement, turn turnMode) []Placement {
	type page struct{ free []Rect }
	var pagesFree []*page
	newPage := func() *page {
		p := &page{free: []Rect{{area.X, area.Y, area.W + gap, area.H + gap}}}
		pagesFree = append(pagesFree, p)
		return p
	}
	occupy := func(p *page, r Rect) {
		var next []Rect
		for _, f := range p.free {
			next = append(next, splitFree(f, r)...)
		}
		p.free = prune(next)
	}
	for _, o := range obstacles {
		for len(pagesFree) <= o.Page {
			newPage()
		}
		occupy(pagesFree[o.Page], Rect{o.X, o.Y, o.W + gap, o.H + gap})
	}

	order := make([]int, len(items))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool {
		ia, ib := items[order[a]], items[order[b]]
		return math.Max(ia.W, ia.H) > math.Max(ib.W, ib.H)
	})

	out := make([]Placement, len(items))
	for _, i := range order {
		w, h := items[i].W+gap, items[i].H+gap
		canTurn := turn != turnNever && items[i].W != items[i].H
		fitsPage := func(w, h float64) bool { return w <= area.W+gap && h <= area.H+gap }
		placed := false
		for pi := 0; !placed; pi++ {
			if pi == len(pagesFree) {
				p := newPage()
				if !fitsPage(w, h) && !(canTurn && fitsPage(h, w)) { // too big for any page: put it alone
					out[i] = Placement{Page: pi, X: area.X, Y: area.Y, W: items[i].W, H: items[i].H}
					occupy(p, Rect{area.X, area.Y, w, h})
					break
				}
			}
			p := pagesFree[pi]
			best, bestScore, bestTurned := -1, math.Inf(1), false
			for fi, f := range p.free {
				if w <= f.W+1e-6 && h <= f.H+1e-6 {
					score := math.Min(f.W-w, f.H-h) + (f.Y+f.X*1e-3)*1e-3 // prefer top-left on ties
					if score < bestScore {
						best, bestScore = fi, score
					}
				}
			}
			if canTurn && (turn == turnBestFit || best < 0) {
				for fi, f := range p.free {
					if h <= f.W+1e-6 && w <= f.H+1e-6 {
						// Turning must fit clearly better than staying upright.
						score := math.Min(f.W-h, f.H-w) + (f.Y+f.X*1e-3)*1e-3 + turnPenalty
						if score < bestScore {
							best, bestScore, bestTurned = fi, score, true
						}
					}
				}
			}
			if best >= 0 {
				f := p.free[best]
				pl := Placement{Page: pi, X: f.X, Y: f.Y, W: items[i].W, H: items[i].H}
				if bestTurned {
					pl.W, pl.H, pl.Rotated = pl.H, pl.W, true
				}
				out[i] = pl
				occupy(p, Rect{f.X, f.Y, pl.W + gap, pl.H + gap})
				placed = true
			}
		}
	}
	return out
}

// splitFree subtracts r from free rect f, returning up to four maximal rects.
func splitFree(f, r Rect) []Rect {
	if r.X >= f.X+f.W || r.X+r.W <= f.X || r.Y >= f.Y+f.H || r.Y+r.H <= f.Y {
		return []Rect{f}
	}
	var out []Rect
	if r.X > f.X {
		out = append(out, Rect{f.X, f.Y, r.X - f.X, f.H})
	}
	if r.X+r.W < f.X+f.W {
		out = append(out, Rect{r.X + r.W, f.Y, f.X + f.W - (r.X + r.W), f.H})
	}
	if r.Y > f.Y {
		out = append(out, Rect{f.X, f.Y, f.W, r.Y - f.Y})
	}
	if r.Y+r.H < f.Y+f.H {
		out = append(out, Rect{f.X, r.Y + r.H, f.W, f.Y + f.H - (r.Y + r.H)})
	}
	return out
}

// prune removes free rects fully contained in another.
func prune(rs []Rect) []Rect {
	contains := func(a, b Rect) bool {
		return b.X >= a.X-1e-9 && b.Y >= a.Y-1e-9 && b.X+b.W <= a.X+a.W+1e-9 && b.Y+b.H <= a.Y+a.H+1e-9
	}
	var out []Rect
	for i, r := range rs {
		if r.W <= 1e-6 || r.H <= 1e-6 {
			continue
		}
		dup := false
		for j, o := range rs {
			if i != j && contains(o, r) && (!contains(r, o) || j < i) {
				dup = true
				break
			}
		}
		if !dup {
			out = append(out, r)
		}
	}
	return out
}
