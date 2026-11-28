package export

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"image/png"
	"io"

	"sheetsmith/internal/params"
)

// svgExporter writes cut lines (optionally with the artwork) as SVG, which
// Cricut Design Space, Silhouette Studio, Inkscape and laser/vinyl cutter
// software all import. Sizes are in real inches so the import scale is exact.
type svgExporter struct{}

func init() { Register(40, svgExporter{}) }

func (svgExporter) Info() Info {
	return Info{ID: "svg", Name: "SVG cut file (Cricut, Silhouette, Inkscape)", Extension: "svg", Params: []params.Spec{
		params.Select("content", "Contents", "cut",
			params.Opt("cut", "Cut lines only"),
			params.Opt("art", "Artwork + cut lines")),
		params.Select("which", "Cut lines for", "used",
			params.Opt("used", "Stickers only"),
			params.Opt("all", "Every cell")),
		params.Color("cutColor", "Cut line color", "#ff0000"),
		dpiSpec("300").ShownWhen("content", "art"),
	}}
}

func (svgExporter) Export(ctx context.Context, job Job, v params.Values, out Output) error {
	ox, oy := v.Float("offsetX", 0), v.Float("offsetY", 0)
	done, total := 0, job.totalItems()
	for pi, pg := range job.Pages {
		var b bytes.Buffer
		fmt.Fprintf(&b, `<?xml version="1.0" encoding="UTF-8"?>
<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" width="%sin" height="%sin" viewBox="0 0 %s %s">
`, trimNum(fmt.Sprintf("%.4f", job.PageW/72)), trimNum(fmt.Sprintf("%.4f", job.PageH/72)), trimNum(fmt.Sprint(job.PageW)), trimNum(fmt.Sprint(job.PageH)))

		if v.String("content", "cut") == "art" {
			b.WriteString(`<g id="artwork">` + "\n")
			for _, it := range pg.Items {
				if err := ctx.Err(); err != nil {
					return err
				}
				img, err := it.Render(ctx, pxPerPt(v))
				if err != nil {
					return err
				}
				var pngBuf bytes.Buffer
				if err := (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&pngBuf, img); err != nil {
					return err
				}
				r := it.Cell.Rect.Grow(it.Cell.Bleed)
				fmt.Fprintf(&b, `<image x="%.3f" y="%.3f" width="%.3f" height="%.3f" preserveAspectRatio="none" xlink:href="data:image/png;base64,%s"/>`+"\n",
					r.X+ox, r.Y+oy, r.W, r.H, base64.StdEncoding.EncodeToString(pngBuf.Bytes()))
				done++
				if job.Progress != nil {
					job.Progress(done, total)
				}
			}
			for _, m := range Marks(job, pg, v) {
				fmt.Fprintf(&b, `<rect x="%.3f" y="%.3f" width="%.3f" height="%.3f" fill="#000"/>`+"\n", m.X+ox, m.Y+oy, m.W, m.H)
			}
			b.WriteString("</g>\n")
		}

		custom, err := resolveCuts(ctx, pg)
		if err != nil {
			return err
		}
		color := v.String("cutColor", "#ff0000")
		fmt.Fprintf(&b, `<g id="cut" fill="none" stroke="%s" stroke-width="0.25">`+"\n", color)
		for _, p := range cutPaths(pg, v.String("which", "used") == "all", custom) {
			fmt.Fprintf(&b, `<path d="%s"/>`+"\n", p.Translate(ox, oy).SVGData())
		}
		b.WriteString("</g>\n</svg>\n")

		w, err := out(pi)
		if err != nil {
			return err
		}
		if _, err := io.Copy(w, &b); err != nil {
			w.Close()
			return err
		}
		if err := w.Close(); err != nil {
			return err
		}
	}
	return nil
}
