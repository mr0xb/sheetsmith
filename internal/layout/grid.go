package layout

import (
	"math"

	"sheetsmith/internal/params"
)

// grid is the standard rows × columns sticker sheet, optionally staggered
// like brickwork.
type grid struct{}

func init() { Register(10, grid{}) }

func (grid) Info() Info {
	return Info{ID: "grid", Name: "Grid", Params: []params.Spec{
		params.Select("sizing", "Sizing", "count",
			params.Opt("count", "Rows × columns fill the page"),
			params.Opt("fixed", "Fixed sticker size"),
		).WithGroup("Grid"),
		params.Number("cols", "Columns", 1, 40, 3, 1).WithGroup("Grid").ShownWhen("sizing", "count"),
		params.Number("rows", "Rows", 1, 40, 4, 1).WithGroup("Grid").ShownWhen("sizing", "count"),
		params.Toggle("square", "Square cells", false).WithGroup("Grid").ShownWhen("sizing", "count"),
		params.Length("cellW", "Sticker width", 18, 2000, 2*in).WithGroup("Grid").ShownWhen("sizing", "fixed"),
		params.Length("cellH", "Sticker height", 18, 2000, 2*in).WithGroup("Grid").ShownWhen("sizing", "fixed"),
		params.Toggle("stagger", "Offset alternate rows (brick)", false).WithGroup("Grid").
			WithHelp("Shifts every other row by half a sticker; those rows get one fewer"),

		params.Length("marginX", "Side margins", 0, 288, 0.25*in).WithGroup("Spacing"),
		params.Length("marginY", "Top / bottom margins", 0, 288, 0.25*in).WithGroup("Spacing"),
		params.Length("gutterX", "Column gap", 0, 288, 0.125*in).WithGroup("Spacing"),
		params.Length("gutterY", "Row gap", 0, 288, 0.125*in).WithGroup("Spacing"),

		params.Select("shape", "Shape", string(ShapeRect), ShapeOptions...).WithGroup("Shape"),
		params.Length("radius", "Corner radius", 0, 144, 0.125*in).WithGroup("Shape").ShownWhen("shape", string(ShapeRounded)),
	}}
}

func (grid) Cells(pw, ph float64, v params.Values) []Cell {
	mx, my := v.Float("marginX", 0), v.Float("marginY", 0)
	gx, gy := v.Float("gutterX", 0), v.Float("gutterY", 0)
	aw, ah := pw-2*mx, ph-2*my
	if aw <= 0 || ah <= 0 {
		return nil
	}
	stagger := v.Bool("stagger", false)

	var cols, rows int
	var cw, ch float64
	if v.String("sizing", "count") == "fixed" {
		cw, ch = v.Float("cellW", 2*in), v.Float("cellH", 2*in)
		cols = int(math.Floor((aw + gx + 1e-6) / (cw + gx)))
		rows = int(math.Floor((ah + gy + 1e-6) / (ch + gy)))
	} else {
		cols, rows = max(1, v.Int("cols", 3)), max(1, v.Int("rows", 4))
		cw = (aw - gx*float64(cols-1)) / float64(cols)
		ch = (ah - gy*float64(rows-1)) / float64(rows)
		if v.Bool("square", false) {
			cw = math.Min(cw, ch)
			ch = cw
		}
	}
	if cols < 1 || rows < 1 || cw <= 0 || ch <= 0 {
		return nil
	}

	gw := float64(cols)*cw + float64(cols-1)*gx
	gh := float64(rows)*ch + float64(rows-1)*gy
	ox, oy := mx+(aw-gw)/2, my+(ah-gh)/2

	shape := Shape(v.String("shape", string(ShapeRect)))
	radius := 0.0
	if shape == ShapeRounded {
		radius = v.Float("radius", 0)
	}
	cells := make([]Cell, 0, rows*cols)
	for r := 0; r < rows; r++ {
		n, shift := cols, 0.0
		if stagger && r%2 == 1 {
			n, shift = cols-1, (cw+gx)/2
		}
		for c := 0; c < n; c++ {
			cells = append(cells, Cell{
				Rect:  Rect{X: ox + shift + float64(c)*(cw+gx), Y: oy + float64(r)*(ch+gy), W: cw, H: ch},
				Shape: shape, Radius: radius,
			})
		}
	}
	return cells
}
