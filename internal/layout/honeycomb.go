package layout

import (
	"math"

	"sheetsmith/internal/params"
)

// honeycomb packs circles or hexagons in offset rows, which fits about 15%
// more round stickers on a page than a square grid.
type honeycomb struct{}

func init() { Register(20, honeycomb{}) }

func (honeycomb) Info() Info {
	return Info{ID: "honeycomb", Name: "Honeycomb (circles / hexagons)", Params: []params.Spec{
		params.Select("shape", "Shape", "ellipse",
			params.Opt("ellipse", "Circles"), params.Opt("hexagon", "Hexagons")).WithGroup("Cells"),
		params.Select("orient", "Hexagon orientation", "pointy",
			params.Opt("pointy", "Pointy top"), params.Opt("flat", "Flat top")).WithGroup("Cells").ShownWhen("shape", "hexagon"),
		params.Length("size", "Width", 18, 1000, 2*in).WithGroup("Cells").
			WithHelp("Circle diameter, or hexagon width (pointy top) / point-to-point width (flat top)"),
		params.Length("gap", "Gap", 0, 144, 0.125*in).WithGroup("Cells"),
		params.Length("marginX", "Side margins", 0, 288, 0.25*in).WithGroup("Spacing"),
		params.Length("marginY", "Top / bottom margins", 0, 288, 0.25*in).WithGroup("Spacing"),
	}}
}

func (honeycomb) Cells(pw, ph float64, v params.Values) []Cell {
	mx, my := v.Float("marginX", 0), v.Float("marginY", 0)
	aw, ah := pw-2*mx, ph-2*my
	size, gap := v.Float("size", 2*in), v.Float("gap", 0)
	if aw <= 0 || ah <= 0 || size <= 0 {
		return nil
	}
	shape := ShapeEllipse
	w, h := size, size
	// Row pitch for touching circles is d·√3/2.
	pitchX, pitchY := w+gap, (w+gap)*math.Sqrt(3)/2
	colShift := false // flat-top hexagons offset alternate columns instead of rows
	if v.String("shape", "ellipse") == "hexagon" {
		shape = ShapeHexagon
		if v.String("orient", "pointy") == "pointy" {
			h = w * 2 / math.Sqrt(3)
			pitchX, pitchY = w+gap, h*0.75+gap*math.Sqrt(3)/2
		} else {
			h = w * math.Sqrt(3) / 2
			pitchX, pitchY = w*0.75+gap*math.Sqrt(3)/2, h+gap
			colShift = true
		}
	}

	var cells []Cell
	if !colShift {
		rows := int(math.Floor((ah-h)/pitchY+1e-6)) + 1
		cols := int(math.Floor((aw-w)/pitchX+1e-6)) + 1
		oddFits := float64(cols-1)*pitchX+pitchX/2+w <= aw+1e-6
		gw := float64(cols-1)*pitchX + w
		if oddFits && rows > 1 {
			gw += pitchX / 2
		}
		gh := float64(rows-1)*pitchY + h
		ox, oy := mx+(aw-gw)/2, my+(ah-gh)/2
		for r := 0; r < max(rows, 0); r++ {
			n, shift := cols, 0.0
			if r%2 == 1 {
				shift = pitchX / 2
				if !oddFits {
					n--
				}
			}
			for c := 0; c < n; c++ {
				cells = append(cells, Cell{Rect: Rect{ox + shift + float64(c)*pitchX, oy + float64(r)*pitchY, w, h}, Shape: shape})
			}
		}
		return cells
	}
	cols := int(math.Floor((aw-w)/pitchX+1e-6)) + 1
	rows := int(math.Floor((ah-h)/pitchY+1e-6)) + 1
	oddFits := float64(rows-1)*pitchY+pitchY/2+h <= ah+1e-6
	gw := float64(cols-1)*pitchX + w
	gh := float64(rows-1)*pitchY + h
	if oddFits && cols > 1 {
		gh += pitchY / 2
	}
	ox, oy := mx+(aw-gw)/2, my+(ah-gh)/2
	for r := 0; r < rows; r++ { // reading order: row by row
		for c := 0; c < cols; c++ {
			shift := 0.0
			if c%2 == 1 {
				if !oddFits && r == rows-1 {
					continue
				}
				shift = pitchY / 2
			}
			cells = append(cells, Cell{Rect: Rect{ox + float64(c)*pitchX, oy + shift + float64(r)*pitchY, w, h}, Shape: shape})
		}
	}
	return cells
}
