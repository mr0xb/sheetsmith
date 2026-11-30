package layout

import (
	"math"

	"sheetsmith/internal/params"
	"sheetsmith/internal/registry"
)

// Rect is a rectangle in points, origin at the page's top-left.
type Rect struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	W float64 `json:"w"`
	H float64 `json:"h"`
}

// Grow returns the rectangle expanded by d on every side.
func (r Rect) Grow(d float64) Rect { return Rect{r.X - d, r.Y - d, r.W + 2*d, r.H + 2*d} }

// Shape of a cell; used to mask the sticker and draw cut lines.
type Shape string

const (
	ShapeRect    Shape = "rect"
	ShapeRounded Shape = "rounded"
	ShapeEllipse Shape = "ellipse"
	ShapeHexagon Shape = "hexagon" // pointy-top if taller than wide, flat-top otherwise
)

// ShapeOptions is the shape picker shared by layouts.
var ShapeOptions = []params.Option{
	params.Opt(string(ShapeRect), "Rectangle"),
	params.Opt(string(ShapeRounded), "Rounded rectangle"),
	params.Opt(string(ShapeEllipse), "Circle / ellipse"),
	params.Opt(string(ShapeHexagon), "Hexagon"),
}

// Cell is one sticker slot.
type Cell struct {
	Index  int     `json:"index"` // global across pages
	Page   int     `json:"page"`
	Rect   Rect    `json:"rect"` // the cut line
	Shape  Shape   `json:"shape"`
	Radius float64 `json:"radius"` // corner radius in points (ShapeRounded)
	// Bleed extends the artwork this far past the cut line (points), so a
	// slightly misaligned cut never shows a white edge.
	Bleed float64 `json:"bleed"`
	// Points is the outline for polygon shapes (hexagon), in page points.
	Points [][2]float64 `json:"points,omitempty"`
	// Rotated means the sticker is turned a quarter turn clockwise on the
	// page (auto-pack with rotation). Rect is its footprint on the page; the
	// sticker itself is Upright(). Renderers draw the upright sticker and
	// turn the result, so every output agrees.
	Rotated bool `json:"rotated,omitempty"`
}

// Upright returns the cell in the sticker's own orientation: for a Rotated
// cell, the rect turned back a quarter turn about its center (W and H
// swapped). Use it for anything measured in the sticker's frame (render
// size, source resolution). Unrotated cells are returned unchanged.
//
// Turning the upright cell's shape clockwise gives exactly the footprint's
// own shape (rect, rounded, ellipse; a pointy-top hexagon becomes flat-top),
// so cut lines can always be drawn from the footprint.
func (c Cell) Upright() Cell {
	if !c.Rotated {
		return c
	}
	r := c.Rect
	c.Rect = Rect{r.X + (r.W-r.H)/2, r.Y + (r.H-r.W)/2, r.H, r.W}
	c.Rotated = false
	if c.Points != nil {
		c.Points = c.Polygon()
	}
	return c
}

// Polygon returns the cell's outline vertices for polygon shapes, or nil.
func (c Cell) Polygon() [][2]float64 {
	if c.Shape != ShapeHexagon {
		return nil
	}
	r := c.Rect
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	if r.H >= r.W { // pointy-top
		return [][2]float64{{cx, r.Y}, {r.X + r.W, r.Y + r.H/4}, {r.X + r.W, r.Y + r.H*3/4}, {cx, r.Y + r.H}, {r.X, r.Y + r.H*3/4}, {r.X, r.Y + r.H/4}}
	}
	return [][2]float64{{r.X, cy}, {r.X + r.W/4, r.Y}, {r.X + r.W*3/4, r.Y}, {r.X + r.W, cy}, {r.X + r.W*3/4, r.Y + r.H}, {r.X + r.W/4, r.Y + r.H}}
}

// Arrange modes for layouts whose cells come from the stickers themselves.
const (
	ArrangeCells = ""     // fixed slots; stickers are assigned to cells
	ArrangePack  = "pack" // each sticker has its own size; positions packed automatically
	ArrangeFree  = "free" // each sticker has its own size and a position the user drags
)

// Info describes a layout to the UI.
type Info struct {
	ID     string        `json:"id"`
	Name   string        `json:"name"`
	Params []params.Spec `json:"params"`
	// Arrange tells the UI how stickers relate to cells (see Arrange* constants).
	Arrange string `json:"arrange,omitempty"`
}

// Layout divides one page into cells.
//
// To add one (label templates, hex grids, circles packed in rows...),
// implement this interface in a new file and call Register from init().
// The Layout panel builds its controls from Info.Params. Optional extras:
// PageSuggester (pick the paper automatically) and ItemLayout (cells derived
// from each sticker's own size).
type Layout interface {
	Info() Info
	// Cells returns the slots for one page of the given size, in reading
	// order. v has been normalized against the full params (see Specs).
	Cells(pageW, pageH float64, v params.Values) []Cell
}

// PageSuggester layouts dictate their paper (e.g. a label sheet product).
type PageSuggester interface {
	SuggestPage(v params.Values) (sizeID string, landscape bool, ok bool)
}

// Item is a sticker's size and position request for ItemLayouts.
type Item struct {
	W, H   float64 // desired size in points (upright; a Rotated cell swaps them)
	X, Y   float64 // requested position (free placement)
	Page   int
	Placed bool // X/Y/Page are set
}

// ItemLayout layouts produce exactly one cell per item, possibly spanning
// several pages. Cells(...) is unused for them.
type ItemLayout interface {
	ArrangeItems(pageW, pageH float64, v params.Values, items []Item) []Cell
	// DefaultSize is the long edge (points) for stickers without their own size.
	DefaultSize(v params.Values) float64
}

var layouts = registry.New[Layout]("layout")

// Register adds a layout.
func Register(order int, l Layout) { layouts.Register(l.Info().ID, order, l) }

// Get returns a layout by ID.
func Get(id string) (Layout, bool) { return layouts.Get(id) }

// commonSpecs are appended to every layout's own params.
func commonSpecs() []params.Spec {
	return append([]params.Spec{
		params.Length("bleed", "Bleed", 0, 36, 0).WithGroup("Cutting").
			WithHelp("Extends artwork past each cut line so a slightly off cut never shows a white edge. Keep gaps at least twice this."),
	}, cricutSpecs()...)
}

// Specs returns a layout's full parameter list (its own + common).
func Specs(l Layout) []params.Spec { return append(l.Info().Params, commonSpecs()...) }

// All lists layout infos with their full parameter lists.
func All() []Info {
	ls := layouts.All()
	out := make([]Info, len(ls))
	for i, l := range ls {
		out[i] = l.Info()
		out[i].Params = Specs(l)
	}
	return out
}

// Arrangement is the result of laying out a document.
type Arrangement struct {
	Cells   []Cell
	Pages   int
	PerPage int    // cells per page for slot layouts (0 for item layouts)
	Arrange string // see Arrange* constants
}

// Compute lays out `pages` pages (at least). For item layouts, items gives
// one entry per sticker and pages grow as needed.
func Compute(id string, pageW, pageH float64, v params.Values, pages int, items []Item) (Arrangement, params.Values, error) {
	l, err := layouts.MustGet(id)
	if err != nil {
		return Arrangement{}, nil, err
	}
	nv := params.Normalize(Specs(l), v)
	pages = max(1, pages)
	bleed := nv.Float("bleed", 0)

	var a Arrangement
	if il, ok := l.(ItemLayout); ok {
		a.Arrange = l.Info().Arrange
		a.Cells = il.ArrangeItems(pageW, pageH, nv, items)
		for _, c := range a.Cells {
			pages = max(pages, c.Page+1)
		}
	} else {
		one := l.Cells(pageW, pageH, nv)
		if w, h, ok := cricutLimit(pageW, pageH, nv); ok {
			one = fitCricutCached(one, pageW, pageH, w, h)
		}
		a.PerPage = len(one)
		for p := 0; p < pages; p++ {
			for _, c := range one {
				c.Page = p
				a.Cells = append(a.Cells, c)
			}
		}
	}
	a.Pages = pages
	for i := range a.Cells {
		c := &a.Cells[i]
		c.Index = i
		c.Bleed = bleed
		if c.Shape == ShapeRounded {
			c.Radius = math.Min(c.Radius, math.Min(c.Rect.W, c.Rect.H)/2)
		}
		c.Points = c.Polygon()
	}
	return a, nv, nil
}
