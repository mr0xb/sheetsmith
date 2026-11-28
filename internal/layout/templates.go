package layout

import (
	"fmt"
	"sync"

	"sheetsmith/internal/params"
)

// Template is a commercial label sheet: exact label size and positions.
// Measurements match the product's published Word template ("Label
// Options › Details"): top/left margin to the first label and the pitch
// (distance from one label's edge to the next one's same edge).
type Template struct {
	ID     string  `json:"id"`
	Name   string  `json:"name"`
	Paper  string  `json:"paper"` // page size ID
	Cols   int     `json:"cols"`
	Rows   int     `json:"rows"`
	W      float64 `json:"w"` // label size, points
	H      float64 `json:"h"`
	Top    float64 `json:"top"`
	Left   float64 `json:"left"`
	HPitch float64 `json:"hPitch"`
	VPitch float64 `json:"vPitch"`
	Shape  Shape   `json:"shape"`
	Radius float64 `json:"radius"`
	User   bool    `json:"user,omitempty"` // saved by the user
}

// Built-in templates. Each is self-consistent (labels + gaps centered on
// the sheet) and matches the published specs. Add more here, or save
// custom ones from the app.
var builtinTemplates = []Template{
	{ID: "avery-5160", Name: "Avery 5160 / 8160 · 1 × 2⅝ in · 30 per sheet", Paper: "letter", Cols: 3, Rows: 10,
		W: 2.625 * in, H: 1 * in, Top: 0.5 * in, Left: 0.1875 * in, HPitch: 2.75 * in, VPitch: 1 * in, Shape: ShapeRect},
	{ID: "avery-5163", Name: "Avery 5163 / 8163 · 2 × 4 in · 10 per sheet", Paper: "letter", Cols: 2, Rows: 5,
		W: 4 * in, H: 2 * in, Top: 0.5 * in, Left: 0.15625 * in, HPitch: 4.1875 * in, VPitch: 2 * in, Shape: ShapeRect},
	{ID: "avery-5164", Name: "Avery 5164 / 8164 · 3⅓ × 4 in · 6 per sheet", Paper: "letter", Cols: 2, Rows: 3,
		W: 4 * in, H: 10.0 / 3 * in, Top: 0.5 * in, Left: 0.15625 * in, HPitch: 4.1875 * in, VPitch: 10.0 / 3 * in, Shape: ShapeRect},
	{ID: "avery-5167", Name: "Avery 5167 / 8167 · ½ × 1¾ in · 80 per sheet", Paper: "letter", Cols: 4, Rows: 20,
		W: 1.75 * in, H: 0.5 * in, Top: 0.5 * in, Left: 0.28125 * in, HPitch: 2.0625 * in, VPitch: 0.5 * in, Shape: ShapeRect},
	{ID: "avery-l7160", Name: "Avery L7160 · 63.5 × 38.1 mm · 21 per sheet (A4)", Paper: "a4", Cols: 3, Rows: 7,
		W: 63.5 * mm, H: 38.1 * mm, Top: 15.15 * mm, Left: 7.25 * mm, HPitch: 66 * mm, VPitch: 38.1 * mm, Shape: ShapeRect},
	{ID: "avery-l7163", Name: "Avery L7163 · 99.1 × 38.1 mm · 14 per sheet (A4)", Paper: "a4", Cols: 2, Rows: 7,
		W: 99.1 * mm, H: 38.1 * mm, Top: 15.15 * mm, Left: 4.65 * mm, HPitch: 101.6 * mm, VPitch: 38.1 * mm, Shape: ShapeRect},
}

var (
	userMu        sync.RWMutex
	userTemplates []Template
)

// SetUserTemplates replaces the user's saved templates (loaded from disk by the app).
func SetUserTemplates(ts []Template) {
	userMu.Lock()
	defer userMu.Unlock()
	userTemplates = append([]Template(nil), ts...)
	for i := range userTemplates {
		userTemplates[i].User = true
	}
}

// Templates lists built-in then user templates.
func Templates() []Template {
	userMu.RLock()
	defer userMu.RUnlock()
	return append(append([]Template(nil), builtinTemplates...), userTemplates...)
}

func findTemplate(id string) (Template, bool) {
	for _, t := range Templates() {
		if t.ID == id {
			return t, true
		}
	}
	return Template{}, false
}

// CustomTemplateID selects the editable measurements.
const CustomTemplateID = "custom"

// TemplateFromValues builds a template from the "custom" fields.
func TemplateFromValues(v params.Values) Template {
	return Template{
		ID: CustomTemplateID, Paper: v.String("paper", "letter"),
		Cols: v.Int("cols", 3), Rows: v.Int("rows", 10),
		W: v.Float("labelW", 2.625*in), H: v.Float("labelH", 1*in),
		Top: v.Float("top", 0.5*in), Left: v.Float("left", 0.1875*in),
		HPitch: v.Float("hPitch", 2.75*in), VPitch: v.Float("vPitch", 1*in),
		Shape: Shape(v.String("shape", string(ShapeRect))), Radius: v.Float("radius", 0),
	}
}

type labelSheet struct{}

func init() { Register(30, labelSheet{}) }

func (labelSheet) Info() Info {
	var opts []params.Option
	for _, t := range Templates() {
		name := t.Name
		if t.User {
			name = "★ " + name
		}
		opts = append(opts, params.Opt(t.ID, name))
	}
	opts = append(opts, params.Opt(CustomTemplateID, "Custom measurements…"))
	var paper []params.Option
	for _, p := range Pages() {
		paper = append(paper, params.Opt(p.ID, p.Name))
	}
	c := func(s params.Spec) params.Spec {
		return s.WithGroup("Measurements").ShownWhen("template", CustomTemplateID)
	}
	return Info{ID: "labels", Name: "Label sheet template", Params: []params.Spec{
		params.Select("template", "Template", builtinTemplates[0].ID, opts...).
			WithHelp("Print a test page on plain paper and hold it against a label sheet before printing on labels"),
		c(params.Select("paper", "Paper", "letter", paper...)),
		c(params.Number("cols", "Columns", 1, 40, 3, 1)),
		c(params.Number("rows", "Rows", 1, 60, 10, 1)),
		c(params.Length("labelW", "Label width", 9, 2000, 2.625*in)),
		c(params.Length("labelH", "Label height", 9, 2000, 1*in)),
		c(params.Length("top", "Top margin", 0, 400, 0.5*in)),
		c(params.Length("left", "Left margin", 0, 400, 0.1875*in)),
		c(params.Length("hPitch", "Horizontal pitch", 9, 2000, 2.75*in).WithHelp("Left edge of one label to the left edge of the next")),
		c(params.Length("vPitch", "Vertical pitch", 9, 2000, 1*in).WithHelp("Top edge of one label to the top edge of the next")),
		c(params.Select("shape", "Shape", string(ShapeRect), ShapeOptions...)),
		params.Length("radius", "Corner radius", 0, 144, 0.0625*in).WithGroup("Measurements").ShownWhen("shape", string(ShapeRounded)),
	}}
}

func (l labelSheet) template(v params.Values) Template {
	id := v.String("template", builtinTemplates[0].ID)
	if id == CustomTemplateID {
		return TemplateFromValues(v)
	}
	if t, ok := findTemplate(id); ok {
		return t
	}
	return builtinTemplates[0]
}

func (l labelSheet) SuggestPage(v params.Values) (string, bool, bool) {
	t := l.template(v)
	if _, ok := pages.Get(t.Paper); !ok {
		return "", false, false
	}
	return t.Paper, false, true
}

func (l labelSheet) Cells(pw, ph float64, v params.Values) []Cell {
	t := l.template(v)
	var cells []Cell
	for r := 0; r < t.Rows; r++ {
		for c := 0; c < t.Cols; c++ {
			cells = append(cells, Cell{
				Rect:  Rect{t.Left + float64(c)*t.HPitch, t.Top + float64(r)*t.VPitch, t.W, t.H},
				Shape: t.Shape, Radius: t.Radius,
			})
		}
	}
	return cells
}

// Validate reports measurement problems (labels overlapping or off the page).
func (t Template) Validate(pw, ph float64) error {
	switch {
	case t.Cols < 1 || t.Rows < 1:
		return fmt.Errorf("needs at least one row and column")
	case t.HPitch+0.01 < t.W || t.VPitch+0.01 < t.H:
		return fmt.Errorf("pitch is smaller than the label, so labels would overlap")
	case t.Left+float64(t.Cols-1)*t.HPitch+t.W > pw+0.5 || t.Top+float64(t.Rows-1)*t.VPitch+t.H > ph+0.5:
		return fmt.Errorf("labels run off the page")
	}
	return nil
}
