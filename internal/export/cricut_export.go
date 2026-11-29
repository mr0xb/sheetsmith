package export

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"strings"

	"golang.org/x/image/vector"

	"sheetsmith/internal/export/density"
	"sheetsmith/internal/layout"
	"sheetsmith/internal/params"
)

// CricutExporterID is the Cricut Print Then Cut exporter.
const CricutExporterID = "cricut"

// CricutMinGap is the clear space Cricut needs between two cut lines (1/16
// in). Closer stickers may merge into one shape when Design Space traces
// the image, and the blade can't cut both lines cleanly.
const CricutMinGap = 72.0 / 16

// cricutExporter writes one PNG per page for Design Space's Print Then Cut:
//
//   - Each sticker is opaque exactly inside its cut line (die-cut contour or
//     cell shape) and transparent outside, so the outline Design Space traces
//     is the cut line. Transparent parts of the artwork inside the cut line
//     are filled with the paper color, so Design Space finds one outline per
//     sticker and cuts no holes.
//   - Sheetsmith's bleed is left out: Design Space adds its own ("Add Bleed").
//   - The image is cropped to the stickers, so its size is the size to set in
//     Design Space, which is reported as a note.
type cricutExporter struct{}

func init() { Register(35, cricutExporter{}) }

func (cricutExporter) Info() Info {
	return Info{ID: CricutExporterID, Name: "Cricut Print Then Cut (PNG for Design Space)", Extension: "png", Params: []params.Spec{
		dpiSpec("300"),
		params.Select("cricutArea", "Print Then Cut area", "current",
			params.Opt("current", "Current Design Space (7.44 × 9.94 in on Letter)"),
			params.Opt(CricutLegacyKey, "Older Design Space (6.75 × 9.25 in)"),
		).WithHelp("Design Space's limit depends on its version, the paper and the machine: pick the smaller area if Design Space shrinks your image"),
	}}
}

func (cricutExporter) Export(ctx context.Context, job Job, v params.Values, out Output) error {
	scale := pxPerPt(v)
	dpi := scale * 72
	bg := params.RGB{R: 255, G: 255, B: 255}
	if job.Background != nil {
		bg = *job.Background
	}
	paper, known := CricutArea(job.PageW, job.PageH, v.String("cricutArea", "current") == CricutLegacyKey)
	if !known {
		// The crop makes Sheetsmith's page size irrelevant; check against Letter.
		paper, _ = CricutArea(8.5*72, 11*72, v.String("cricutArea", "current") == CricutLegacyKey)
		job.warn(fmt.Sprintf("This sheet's %s × %s in paper isn't a Design Space Print Then Cut size; the stickers were checked against %s, the paper to choose in Design Space.",
			inches(job.PageW), inches(job.PageH), paper.Name))
	}

	done, total := 0, job.totalItems()
	var sizes []string
	for pi, pg := range job.Pages {
		if len(pg.Items) == 0 {
			continue
		}
		custom, err := resolveCuts(ctx, pg)
		if err != nil {
			return err
		}
		cuts := make([]Path, len(pg.Items))
		bounds := make([]layout.Rect, len(pg.Items))
		for i, it := range pg.Items {
			if p, ok := custom[it.Cell.Index]; ok && len(p) > 0 {
				cuts[i] = p
			} else {
				cuts[i] = CellPath(it.Cell)
			}
			bounds[i] = pathBounds(cuts[i])
		}
		content, _, fits := CricutFit(bounds, paper.MaxW, paper.MaxH)
		if !fits {
			job.warn(fmt.Sprintf("%sThe stickers span %s × %s in, larger than Cricut's %s × %s in Print Then Cut area on %s. Design Space would shrink the image; move the stickers closer together or use fewer per page.",
				pagePrefix(pi, len(job.Pages)), inches(content.W), inches(content.H), inches(paper.MaxW), inches(paper.MaxH), paper.Name))
		}
		cricutGapWarnings(job, pg, cuts, bounds, pi)

		crop := pxRect(content, scale)
		canvas := image.NewNRGBA(image.Rect(0, 0, crop.Dx(), crop.Dy()))
		for i, it := range pg.Items {
			if err := ctx.Err(); err != nil {
				return err
			}
			art, err := it.Render(ctx, scale)
			if err != nil {
				return err
			}
			drawCricutItem(canvas, crop.Min, scale, art, it.Cell.Rect.Grow(it.Cell.Bleed), cuts[i], bg)
			done++
			if job.Progress != nil {
				job.Progress(done, total)
			}
		}

		w, err := out(pi)
		if err != nil {
			return err
		}
		mw := density.NewPNGWriter(w, dpi)
		if err := (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(mw, canvas); err != nil {
			w.Close()
			return err
		}
		if err := mw.Flush(); err != nil {
			w.Close()
			return err
		}
		if err := w.Close(); err != nil {
			return err
		}
		size := fmt.Sprintf("%s × %s in", inchesPx(crop.Dx(), dpi), inchesPx(crop.Dy(), dpi))
		sizes = append(sizes, pagePrefix(pi, len(job.Pages))+size)
	}

	if len(sizes) == 0 {
		return fmt.Errorf("the sheet is empty")
	}
	sizeStep := "set its size to " + sizes[0] + " (Edit bar › Size, keep the lock closed)"
	if len(sizes) > 1 {
		sizeStep = "set each image's size (Edit bar › Size, keep the lock closed): " + strings.Join(sizes, "; ")
	}
	job.note("In Cricut Design Space: Upload › Upload Image, choose the PNG and pick \"Print Then Cut image\". Each sticker is cut along its outline.")
	job.note("Add it to the canvas and " + sizeStep + ". Design Space doesn't always read the image's resolution, so check the size.")
	job.note(fmt.Sprintf("Click Make It, choose %s paper and keep \"Add Bleed\" on (Sheetsmith leaves the bleed to Design Space). Print from Design Space, then put the sheet on the mat and cut. A Cricut Joy can't do Print Then Cut.", paper.Name))
	return nil
}

func pagePrefix(page, pages int) string {
	if pages <= 1 {
		return ""
	}
	return fmt.Sprintf("Page %d: ", page+1)
}

// inchesPx formats a pixel length at dpi as inches, to the hundredth.
func inchesPx(px int, dpi float64) string {
	return trimNum(fmt.Sprintf("%.2f", float64(px)/dpi))
}

// drawCricutItem draws one sticker onto canvas (whose pixel (0,0) is page
// pixel origin): its artwork over the paper color, masked to its cut line.
func drawCricutItem(canvas *image.NRGBA, origin image.Point, scale float64, art *image.NRGBA, artRect layout.Rect, cut Path, bg params.RGB) {
	b := pathBounds(cut)
	box := pxRect(b, scale).Sub(origin)
	if box.Empty() {
		return
	}
	// Mask: the cut line's inside, anti-aliased.
	r := vector.NewRasterizer(box.Dx(), box.Dy())
	ox, oy := float64(box.Min.X+origin.X), float64(box.Min.Y+origin.Y)
	for _, poly := range cut.Flatten(0.1) {
		if len(poly) < 3 {
			continue
		}
		r.MoveTo(float32(poly[0][0]*scale-ox), float32(poly[0][1]*scale-oy))
		for _, q := range poly[1:] {
			r.LineTo(float32(q[0]*scale-ox), float32(q[1]*scale-oy))
		}
		r.ClosePath()
	}
	mask := image.NewAlpha(image.Rect(0, 0, box.Dx(), box.Dy()))
	r.Draw(mask, mask.Bounds(), image.Opaque, image.Point{})

	// Layer: the paper color with the artwork over it.
	layer := image.NewNRGBA(mask.Bounds())
	draw.Draw(layer, layer.Bounds(), image.NewUniform(color.NRGBA{bg.R, bg.G, bg.B, 255}), image.Point{}, draw.Src)
	if art != nil {
		at := image.Pt(int(math.Round(artRect.X*scale)), int(math.Round(artRect.Y*scale))).Sub(origin).Sub(box.Min)
		draw.Draw(layer, art.Rect.Add(at), art, art.Rect.Min, draw.Over)
	}
	draw.DrawMask(canvas, box, layer, image.Point{}, mask, image.Point{}, draw.Over)
}

// pxRect is the pixel rectangle covering r at scale. The small tolerance
// keeps float noise (72 × 150/72 = 150.00000000000003) from adding a pixel.
func pxRect(r layout.Rect, scale float64) image.Rectangle {
	const eps = 1e-6
	return image.Rect(
		int(math.Floor(r.X*scale+eps)), int(math.Floor(r.Y*scale+eps)),
		int(math.Ceil((r.X+r.W)*scale-eps)), int(math.Ceil((r.Y+r.H)*scale-eps)))
}

// pathBounds is the bounding box of a path's outline (control points of
// curves included, which only ever makes it slightly larger).
func pathBounds(p Path) layout.Rect {
	x0, y0, x1, y1 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	add := func(q Pt) {
		x0, y0 = math.Min(x0, q[0]), math.Min(y0, q[1])
		x1, y1 = math.Max(x1, q[0]), math.Max(y1, q[1])
	}
	for _, sp := range p {
		add(sp.Start)
		for _, s := range sp.Segs {
			if s.Cubic {
				add(s.C1)
				add(s.C2)
			}
			add(s.P)
		}
	}
	if math.IsInf(x0, 1) {
		return layout.Rect{}
	}
	return layout.Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
}

// cricutGapWarnings warns about stickers whose cut lines are closer than
// CricutMinGap.
func cricutGapWarnings(job Job, pg Page, cuts []Path, bounds []layout.Rect, page int) {
	type pair struct {
		a, b int
		d    float64
	}
	var near []pair
	polys := make([][][]Pt, len(cuts))
	for i := range cuts {
		for j := i + 1; j < len(cuts); j++ {
			if rectGap(bounds[i], bounds[j]) >= CricutMinGap {
				continue
			}
			if polys[i] == nil {
				polys[i] = cuts[i].Flatten(0.25)
			}
			if polys[j] == nil {
				polys[j] = cuts[j].Flatten(0.25)
			}
			if d := polyDist(polys[i], polys[j]); d < CricutMinGap {
				near = append(near, pair{i, j, d})
			}
		}
	}
	if len(near) == 0 {
		return
	}
	name := func(i int) string {
		if n := strings.TrimSpace(pg.Items[i].Name); n != "" {
			return fmt.Sprintf("%q", n)
		}
		return fmt.Sprintf("the sticker in cell %d", pg.Items[i].Cell.Index+1)
	}
	var list []string
	for k, c := range near {
		if k == 3 {
			list = append(list, fmt.Sprintf("and %d more", len(near)-3))
			break
		}
		gap := "touch"
		if c.d > 0.05 {
			gap = fmt.Sprintf("are %s mm apart", trimNum(fmt.Sprintf("%.1f", c.d/mm)))
		}
		list = append(list, fmt.Sprintf("%s and %s %s", name(c.a), name(c.b), gap))
	}
	job.warn(fmt.Sprintf("%sSome stickers are too close for a Cricut to cut separately (%s). Leave at least 1/16 in (1.6 mm) between cut lines: increase the gaps in the layout.",
		pagePrefix(page, len(job.Pages)), strings.Join(list, "; ")))
}

// rectGap is the distance between two rectangles (0 when they overlap).
func rectGap(a, b layout.Rect) float64 {
	dx := math.Max(0, math.Max(a.X-(b.X+b.W), b.X-(a.X+a.W)))
	dy := math.Max(0, math.Max(a.Y-(b.Y+b.H), b.Y-(a.Y+a.H)))
	return math.Hypot(dx, dy)
}

// polyDist is the smallest distance between two sets of closed polylines:
// 0 when they cross, or when one lies inside the other.
func polyDist(a, b [][]Pt) float64 {
	best := math.Inf(1)
	for _, pa := range a {
		for _, pb := range b {
			for i := range pa {
				p1, p2 := pa[i], pa[(i+1)%len(pa)]
				for j := range pb {
					q1, q2 := pb[j], pb[(j+1)%len(pb)]
					if d := segDist(p1, p2, q1, q2); d < best {
						if d == 0 {
							return 0
						}
						best = d
					}
				}
			}
		}
	}
	// One inside the other: they overlap without their lines crossing.
	if len(a) > 0 && len(b) > 0 && len(a[0]) > 0 && len(b[0]) > 0 &&
		(insideAny(a[0][0], b) || insideAny(b[0][0], a)) {
		return 0
	}
	return best
}

func insideAny(p Pt, polys [][]Pt) bool {
	for _, poly := range polys {
		in := false
		for i, j := 0, len(poly)-1; i < len(poly); j, i = i, i+1 {
			a, b := poly[i], poly[j]
			if (a[1] > p[1]) != (b[1] > p[1]) && p[0] < (b[0]-a[0])*(p[1]-a[1])/(b[1]-a[1])+a[0] {
				in = !in
			}
		}
		if in {
			return true
		}
	}
	return false
}

// segDist is the distance between segments p1p2 and q1q2.
func segDist(p1, p2, q1, q2 Pt) float64 {
	if segsCross(p1, p2, q1, q2) {
		return 0
	}
	return math.Min(math.Min(ptSegDist(p1, q1, q2), ptSegDist(p2, q1, q2)), math.Min(ptSegDist(q1, p1, p2), ptSegDist(q2, p1, p2)))
}

func ptSegDist(p, a, b Pt) float64 {
	dx, dy := b[0]-a[0], b[1]-a[1]
	l := dx*dx + dy*dy
	t := 0.0
	if l > 0 {
		t = math.Max(0, math.Min(1, ((p[0]-a[0])*dx+(p[1]-a[1])*dy)/l))
	}
	return math.Hypot(p[0]-(a[0]+t*dx), p[1]-(a[1]+t*dy))
}

func segsCross(p1, p2, q1, q2 Pt) bool {
	cross := func(o, a, b Pt) float64 { return (a[0]-o[0])*(b[1]-o[1]) - (a[1]-o[1])*(b[0]-o[0]) }
	d1, d2 := cross(q1, q2, p1), cross(q1, q2, p2)
	d3, d4 := cross(p1, p2, q1), cross(p1, p2, q2)
	return ((d1 > 0) != (d2 > 0)) && ((d3 > 0) != (d4 > 0)) && d1 != 0 && d2 != 0 && d3 != 0 && d4 != 0
}

// inches formats points as inches with up to two decimals.
func inches(pt float64) string { return trimNum(fmt.Sprintf("%.2f", pt/inch)) }
