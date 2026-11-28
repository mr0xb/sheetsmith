package export

import (
	"context"
	"image"
	"image/jpeg"
	"image/png"
	"io"

	"sheetsmith/internal/export/density"
	"sheetsmith/internal/layout"
	"sheetsmith/internal/params"
	"sheetsmith/internal/render"
)

// rasterExporter renders the whole page into one image, then encodes it.
type rasterExporter struct {
	info   Info
	opaque bool // force a background (formats without alpha)
	encode func(w io.Writer, img image.Image, v params.Values) error
}

func (r rasterExporter) Info() Info { return r.info }

func (r rasterExporter) Export(ctx context.Context, job Job, v params.Values, out Output) error {
	scale := pxPerPt(v)
	bg := job.Background
	if !r.opaque && v.Bool("transparent", false) {
		bg = nil
	} else if bg == nil {
		bg = &params.RGB{R: 255, G: 255, B: 255}
	}
	ox, oy := v.Float("offsetX", 0), v.Float("offsetY", 0)
	done, total := 0, job.totalItems()
	for pi, pg := range job.Pages {
		imgs := make([]*image.NRGBA, len(pg.Items))
		rects := make([]layout.Rect, len(pg.Items))
		for i, it := range pg.Items {
			if err := ctx.Err(); err != nil {
				return err
			}
			img, err := it.Render(ctx, scale)
			if err != nil {
				return err
			}
			rect := it.Cell.Rect.Grow(it.Cell.Bleed)
			rect.X, rect.Y = rect.X+ox, rect.Y+oy
			imgs[i], rects[i] = img, rect
			done++
			if job.Progress != nil {
				job.Progress(done, total)
			}
		}
		marks := Marks(job, pg, v)
		for i := range marks {
			marks[i].X, marks[i].Y = marks[i].X+ox, marks[i].Y+oy
		}
		page := render.ComposePage(job.PageW, job.PageH, scale, bg, rects, imgs, marks)
		w, err := out(pi)
		if err != nil {
			return err
		}
		if err := r.encode(w, page, v); err != nil {
			w.Close()
			return err
		}
		if err := w.Close(); err != nil {
			return err
		}
	}
	return nil
}

func init() {
	Register(20, rasterExporter{
		info: Info{ID: "png", Name: "PNG image", Extension: "png", Params: []params.Spec{
			dpiSpec("300"),
			params.Toggle("transparent", "Transparent background", false),
		}},
		encode: func(w io.Writer, img image.Image, v params.Values) error {
			// Record the resolution (pHYs) so other apps open the page at its real size.
			mw := density.NewPNGWriter(w, pxPerPt(v)*72)
			if err := (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(mw, img); err != nil {
				return err
			}
			return mw.Flush()
		},
	})
	Register(30, rasterExporter{
		info: Info{ID: "jpeg", Name: "JPEG image", Extension: "jpg", Params: []params.Spec{
			dpiSpec("300"),
			params.Slider("quality", "Quality", 50, 100, 92, 1),
		}},
		opaque: true,
		encode: func(w io.Writer, img image.Image, v params.Values) error {
			// Record the resolution (JFIF density) so other apps open the page at its real size.
			mw := density.NewJPEGWriter(w, pxPerPt(v)*72)
			if err := jpeg.Encode(mw, img, &jpeg.Options{Quality: v.Int("quality", 92)}); err != nil {
				return err
			}
			return mw.Flush()
		},
	})
}
