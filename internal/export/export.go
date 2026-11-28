// Package export writes the finished sheet(s) to files.
//
// To add an output format, implement Exporter in a new file and Register it
// from init(). Its Params appear in the Export dialog automatically, along
// with the common options every exporter gets (marks, alignment offset).
package export

import (
	"context"
	"image"
	"io"

	"sheetsmith/internal/layout"
	"sheetsmith/internal/params"
	"sheetsmith/internal/registry"
)

// Info describes an exporter to the UI.
type Info struct {
	ID        string        `json:"id"`
	Name      string        `json:"name"`
	Extension string        `json:"extension"` // without dot
	Params    []params.Spec `json:"params"`
	// MultiPage is true when one file holds every page (PDF). Otherwise
	// each page is written to its own file.
	MultiPage bool `json:"multiPage"`
}

// Item is one sticker. Render produces its pixels at the requested
// resolution: the cut rect grown by the cell's bleed.
type Item struct {
	Cell   layout.Cell
	Render func(ctx context.Context, pxPerPt float64) (*image.NRGBA, error)
	// CutPath, if set, returns the sticker's own cut line (die-cut contour)
	// instead of the cell's shape.
	CutPath func(ctx context.Context) (Path, error)
}

// resolveCuts computes custom cut paths for a page's items, by cell index.
func resolveCuts(ctx context.Context, pg Page) (map[int]Path, error) {
	out := map[int]Path{}
	for _, it := range pg.Items {
		if it.CutPath == nil {
			continue
		}
		p, err := it.CutPath(ctx)
		if err != nil {
			return nil, err
		}
		out[it.Cell.Index] = p
	}
	return out, nil
}

// Page is one sheet of paper.
type Page struct {
	Cells []layout.Cell // every slot on the page (for cut lines)
	Items []Item        // stickers on the page
}

// Job is everything an exporter needs.
type Job struct {
	PageW, PageH float64     // points
	Background   *params.RGB // nil = none/transparent
	Pages        []Page
	Progress     func(done, total int) // optional
	Warn         func(msg string)      // optional: non-fatal problems to show the user
}

func (j Job) totalItems() int {
	n := 0
	for _, p := range j.Pages {
		n += len(p.Items)
	}
	return n
}

func (j Job) warn(msg string) {
	if j.Warn != nil {
		j.Warn(msg)
	}
}

// Output opens the file for a page. MultiPage exporters call it once with 0.
type Output func(page int) (io.WriteCloser, error)

// Exporter writes a Job.
type Exporter interface {
	Info() Info
	Export(ctx context.Context, job Job, v params.Values, out Output) error
}

var reg = registry.New[Exporter]("exporter")

// Register adds an exporter.
func Register(order int, e Exporter) { reg.Register(e.Info().ID, order, e) }

// Get returns an exporter by ID.
func Get(id string) (Exporter, bool) { return reg.Get(id) }

// Specs returns an exporter's full parameter list (its own + common).
func Specs(e Exporter) []params.Spec { return append(e.Info().Params, commonSpecs(e.Info().ID)...) }

// All lists exporter infos with their full parameter lists.
func All() []Info {
	es := reg.All()
	out := make([]Info, len(es))
	for i, e := range es {
		out[i] = e.Info()
		out[i].Params = Specs(e)
	}
	return out
}

func dpiSpec(def string) params.Spec {
	return params.Select("dpi", "Resolution", def,
		params.Opt("150", "150 DPI (draft)"),
		params.Opt("300", "300 DPI (print)"),
		params.Opt("600", "600 DPI (high quality)"),
	)
}

func pxPerPt(v params.Values) float64 {
	switch v.String("dpi", "300") {
	case "150":
		return 150.0 / 72
	case "600":
		return 600.0 / 72
	}
	return 300.0 / 72
}

const mm = 72.0 / 25.4

func commonSpecs(exporterID string) []params.Spec {
	marks := []params.Option{
		params.Opt("none", "None"),
		params.Opt("crop", "Crop marks (for a paper trimmer)"),
		params.Opt("silhouette", "Silhouette print & cut (Type 1)"),
	}
	if cricutExporters[exporterID] {
		marks = append(marks, params.Opt("cricut", "Cricut Print Then Cut (no marks, checks the size)"))
	}
	return []params.Spec{
		params.Select("marks", "Marks", "none", marks...).WithGroup("Marks").
			WithHelp("Cricut Design Space adds its own marks: choose Cricut Print Then Cut to check the stickers fit its printable area."),
		params.Length("markInset", "Mark inset", 3*mm, 30*mm, 10*mm).WithGroup("Marks").ShownWhen("marks", "silhouette").
			WithHelp("Must match the inset set in Silhouette Studio's Registration Marks panel"),
		params.Select("cricutArea", "Print Then Cut area", "current",
			params.Opt("current", "Current Design Space (7.44 × 9.94 in on Letter)"),
			params.Opt(CricutLegacyKey, "Older Design Space (6.75 × 9.25 in)"),
		).WithGroup("Marks").ShownWhen("marks", "cricut").
			WithHelp("Design Space's limit depends on its version, the paper and the machine: pick the smaller area if Design Space resizes your sheet"),
		params.Length("offsetX", "Shift right", -36, 36, 0).WithGroup("Printer alignment").
			WithHelp("If your printer prints off-center, print a test page, measure, and correct here"),
		params.Length("offsetY", "Shift down", -36, 36, 0).WithGroup("Printer alignment"),
	}
}
