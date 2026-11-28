package export

import (
	"context"

	"sheetsmith/internal/export/pdfdoc"
	"sheetsmith/internal/layout"
	"sheetsmith/internal/params"
)

type pdfExporter struct{}

func init() { Register(10, pdfExporter{}) }

func (pdfExporter) Info() Info {
	return Info{ID: "pdf", Name: "PDF (recommended for printing)", Extension: "pdf", MultiPage: true, Params: []params.Spec{
		dpiSpec("300"),
		params.Select("encoding", "Image compression", "jpeg",
			params.Opt("jpeg", "JPEG (smaller file)"),
			params.Opt("lossless", "Lossless (larger file)"),
		),
		params.Slider("quality", "JPEG quality", 50, 100, 95, 1).ShownWhen("encoding", "jpeg"),
		params.Toggle("srgb", "Embed sRGB color profile", true).
			WithHelp("Tags images as sRGB so print shops and color-managed printers reproduce colors as intended"),
		params.Select("cutLines", "Cut lines", "none",
			params.Opt("none", "None"),
			params.Opt("all", "All cells"),
			params.Opt("used", "Only cells with stickers"),
		).WithGroup("Cutting"),
		params.Color("cutColor", "Cut line color", "#ff00ff").WithGroup("Cutting").ShownWhen("cutLines", "all", "used"),
		params.Toggle("cutDashed", "Dashed cut lines", false).WithGroup("Cutting").ShownWhen("cutLines", "all", "used"),
	}}
}

func (pdfExporter) Export(ctx context.Context, job Job, v params.Values, out Output) error {
	doc := pdfdoc.New()
	if v.Bool("srgb", true) {
		doc.UseSRGB()
	}
	enc := pdfdoc.JPEG
	if v.String("encoding", "jpeg") == "lossless" {
		enc = pdfdoc.Lossless
	}
	scale := pxPerPt(v)
	ox, oy := v.Float("offsetX", 0), v.Float("offsetY", 0)
	shift := func(r layout.Rect) layout.Rect { r.X += ox; r.Y += oy; return r }
	done, total := 0, job.totalItems()

	for _, pg := range job.Pages {
		page := doc.AddPage(job.PageW, job.PageH)
		if job.Background != nil && *job.Background != (params.RGB{R: 255, G: 255, B: 255}) {
			bg := *job.Background
			page.FillRect(0, 0, job.PageW, job.PageH, bg.R, bg.G, bg.B)
		}
		for _, it := range pg.Items {
			if err := ctx.Err(); err != nil {
				return err
			}
			img, err := it.Render(ctx, scale)
			if err != nil {
				return err
			}
			h, err := doc.AddImage(img, enc, v.Int("quality", 95))
			if err != nil {
				return err
			}
			r := shift(it.Cell.Rect.Grow(it.Cell.Bleed))
			page.DrawImage(h, r.X, r.Y, r.W, r.H)
			done++
			if job.Progress != nil {
				job.Progress(done, total)
			}
		}
		if mode := v.String("cutLines", "none"); mode != "none" {
			custom, err := resolveCuts(ctx, pg)
			if err != nil {
				return err
			}
			c, _ := params.ParseHexColor(v.String("cutColor", "#ff00ff"))
			var dash []float64
			if v.Bool("cutDashed", false) {
				dash = []float64{3, 2}
			}
			for _, p := range cutPaths(pg, mode == "all", custom) {
				drawPath(page, p.Translate(ox, oy), c, dash)
			}
		}
		for _, m := range Marks(job, pg, v) {
			m = shift(m)
			page.FillRect(m.X, m.Y, m.W, m.H, 0, 0, 0)
		}
		page.Finish()
	}
	w, err := out(0)
	if err != nil {
		return err
	}
	if _, err := doc.WriteTo(w); err != nil {
		w.Close()
		return err
	}
	return w.Close()
}

// drawPath strokes a cut path as a vector outline that cutting software can trace.
func drawPath(page *pdfdoc.Page, p Path, c params.RGB, dash []float64) {
	if len(p) == 0 {
		return
	}
	pa := page.BeginPath()
	for _, sp := range p {
		pa.MoveTo(sp.Start[0], sp.Start[1])
		for _, s := range sp.Segs {
			if s.Cubic {
				pa.CurveTo(s.C1[0], s.C1[1], s.C2[0], s.C2[1], s.P[0], s.P[1])
			} else {
				pa.LineTo(s.P[0], s.P[1])
			}
		}
		pa.Close()
	}
	pa.Stroke(0.25, c.R, c.G, c.B, dash)
}
