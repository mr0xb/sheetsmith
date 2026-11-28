// Package render turns a sticker (source image + transform + adjustment
// stack) into pixels for one cell. Previews and print exports both go
// through RenderCell, so what you see is what prints.
package render

import (
	"image"
	"image/color"
	"math"

	"golang.org/x/image/draw"
	"golang.org/x/image/math/f64"

	"sheetsmith/internal/adjust"
	"sheetsmith/internal/imgutil"
	"sheetsmith/internal/layout"
	"sheetsmith/internal/params"
)

// Fit modes.
const (
	FitCover   = "cover"
	FitContain = "contain"
	FitStretch = "stretch"
)

// TransformSpecs are the per-sticker placement controls. Add a spec here and
// read it in RenderCell to add a new placement control; the Transform panel
// picks it up automatically.
func TransformSpecs() []params.Spec {
	return append([]params.Spec{
		params.Select("fit", "Fit", FitCover,
			params.Opt(FitCover, "Fill cell (crop)"),
			params.Opt(FitContain, "Fit inside cell"),
			params.Opt(FitStretch, "Stretch"),
		),
		params.Slider("zoom", "Zoom", 10, 400, 100, 1).WithUnit("%"),
		params.Slider("offsetX", "Pan X", -100, 100, 0, 1).WithUnit("%"),
		params.Slider("offsetY", "Pan Y", -100, 100, 0, 1).WithUnit("%"),
		params.Slider("rotation", "Rotation", -180, 180, 0, 1).WithUnit("°"),
		params.Toggle("flipH", "Flip horizontal", false),
		params.Toggle("flipV", "Flip vertical", false),
		params.Toggle("fill", "Fill background", false).WithGroup("Background"),
		params.Color("fillColor", "Background color", "#ffffff").WithGroup("Background").ShownWhen("fill", "true"),
		params.Toggle("border", "Show border", false).WithGroup("Border").WithHelp("Ignored for die-cut stickers, which have their own outline"),
		params.Color("borderColor", "Border color", "#000000").WithGroup("Border").ShownWhen("border", "true"),
		params.Length("borderWidth", "Border width", 0.25, 36, 2).WithGroup("Border").ShownWhen("border", "true").
			WithHelp("Drawn inside the cell edge, so it never gets cut off"),
	}, dieCutSpecs()...)
}

// Quality selects the resampling filter.
type Quality int

const (
	Preview Quality = iota // fast bilinear
	Print                  // Catmull-Rom
)

// Request describes one cell render.
type Request struct {
	Source      image.Image // *image.NRGBA or *image.RGBA preferred (fast paths)
	Cell        layout.Cell
	PxPerPt     float64
	Transform   params.Values
	Adjustments []adjust.Instance
	Quality     Quality
	// Text, if set, is drawn over the source image (or on its own for text
	// stickers, which have no Source).
	Text *Text
}

// sourceImage treats a typed nil (e.g. a nil *image.NRGBA) as no image.
func sourceImage(img image.Image) image.Image {
	switch s := img.(type) {
	case *image.NRGBA:
		if s == nil {
			return nil
		}
	case *image.RGBA:
		if s == nil {
			return nil
		}
	}
	return img
}

// PixelSize returns the output size of the cell at PxPerPt.
func (r Request) PixelSize() (int, int) {
	g := r.Cell.Rect.Grow(r.Cell.Bleed)
	return max(1, int(math.Round(g.W*r.PxPerPt))), max(1, int(math.Round(g.H*r.PxPerPt)))
}

// RenderCell renders a sticker into a new image covering its cell plus
// bleed. The order is: place the image (and draw any text), adjust it, then either build the
// die-cut backing or clip to the cell shape, put the background fill
// underneath, and draw the border on top.
func RenderCell(req Request) *image.NRGBA {
	img, _ := renderCell(req, false)
	return img
}

// CutContour traces a die-cut sticker's cut line in page points. It renders
// the sticker at pxPerPt (the outline is derived from the artwork after
// adjustments). ok is false when the sticker doesn't use a die-cut outline.
func CutContour(req Request) (loops [][][2]float64, ok bool) {
	t := params.Normalize(TransformSpecs(), req.Transform)
	if !t.Bool("dieCut", false) {
		return nil, false
	}
	img, cov := renderCell(req, true)
	w, h := img.Rect.Dx(), img.Rect.Dy()
	ox, oy := req.Cell.Rect.X-req.Cell.Bleed, req.Cell.Rect.Y-req.Cell.Bleed
	for _, loop := range traceContours(cov, w, h, 0.35) {
		pts := make([][2]float64, len(loop))
		for i, p := range loop {
			pts[i] = [2]float64{ox + p[0]/req.PxPerPt, oy + p[1]/req.PxPerPt}
		}
		loops = append(loops, pts)
	}
	return loops, true
}

// renderCell does the work; with wantCut it also returns the die-cut
// outline coverage at the cut line (without bleed).
func renderCell(req Request, wantCut bool) (*image.NRGBA, []float32) {
	if req.Cell.Rotated { // render the sticker upright, then turn it onto the page
		up := req
		up.Cell = req.Cell.Upright()
		img, cut := renderCell(up, wantCut)
		return rotateCW(img), rotateCoverageCW(cut, img.Rect.Dx(), img.Rect.Dy())
	}
	w, h := req.PixelSize()
	t := params.Normalize(TransformSpecs(), req.Transform)
	bpx := req.Cell.Bleed * req.PxPerPt
	dc, isDieCut := dieCutFrom(t, req.PxPerPt)
	inset := 0.0
	if isDieCut {
		// Shrink the artwork so its outline fits inside the cell.
		inset = math.Min(dc.widthPx, math.Min(req.Cell.Rect.W, req.Cell.Rect.H)*req.PxPerPt/3)
	}

	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	// Compose against the cut size so bleed only reveals more of the image.
	cw, ch := req.Cell.Rect.W*req.PxPerPt-2*inset, req.Cell.Rect.H*req.PxPerPt-2*inset
	if src := sourceImage(req.Source); src != nil {
		req.Source = src
		sb := req.Source.Bounds()
		m := placement(float64(sb.Dx()), float64(sb.Dy()), cw, ch, t)
		m = mul(f64.Aff3{1, 0, bpx + inset, 0, 1, bpx + inset}, m)
		m = mul(m, f64.Aff3{1, 0, -float64(sb.Min.X), 0, 1, -float64(sb.Min.Y)}) // non-zero source origins
		var interp draw.Interpolator = draw.BiLinear
		if req.Quality == Print {
			interp = draw.CatmullRom
		}
		interp.Transform(dst, m, req.Source, sb, draw.Over, nil)
	}
	if req.Text != nil {
		drawText(dst, req.Text, t, bpx+inset, cw, ch, req.PxPerPt)
	}

	out := toNRGBA(dst)
	adjust.ApplyStack(out, req.Adjustments, adjust.Context{PxPerPt: req.PxPerPt})

	var cut []float32
	if isDieCut {
		if wantCut {
			cut = outlineCoverage(out, inset, dc.smoothPx)
		}
		compositeBacking(out, outlineCoverage(out, inset+bpx, dc.smoothPx), dc.color)
	}
	if t.Bool("fill", false) {
		c, _ := params.ParseHexColor(t.String("fillColor", "#ffffff"))
		fillUnder(out, c)
	}
	if !isDieCut { // the die-cut outline replaces the cell's shape and border
		dist := edgeDistance(req.Cell, w, h, req.PxPerPt)
		applyMask(out, req.Cell, dist, bpx)
		if t.Bool("border", false) {
			c, _ := params.ParseHexColor(t.String("borderColor", "#000000"))
			drawBorder(out, dist, bpx, t.Float("borderWidth", 2)*req.PxPerPt, c)
		}
	}
	return out, cut
}

// fillUnder composites a solid color beneath the image.
func fillUnder(img *image.NRGBA, c params.RGB) {
	imgutil.ParallelRows(img.Rect.Dy(), func(y0, y1 int) {
		for y := y0; y < y1; y++ {
			row := img.Pix[y*img.Stride : y*img.Stride+img.Rect.Dx()*4]
			for i := 0; i < len(row); i += 4 {
				a := float64(row[i+3]) / 255
				row[i] = uint8(float64(row[i])*a + float64(c.R)*(1-a) + 0.5)
				row[i+1] = uint8(float64(row[i+1])*a + float64(c.G)*(1-a) + 0.5)
				row[i+2] = uint8(float64(row[i+2])*a + float64(c.B)*(1-a) + 0.5)
				row[i+3] = 255
			}
		}
	})
}

// SourceScale returns how many output pixels one source pixel covers for a
// source of sw×sh drawn into a cw×ch pixel cell. Above 1 the source is being
// enlarged, so callers may want a higher-resolution source. cw×ch is the
// sticker's own (upright) size: see layout.Cell.Upright.
func SourceScale(sw, sh, cw, ch float64, transform params.Values) float64 {
	m := placement(sw, sh, cw, ch, params.Normalize(TransformSpecs(), transform))
	return math.Max(math.Hypot(m[0], m[3]), math.Hypot(m[1], m[4]))
}

// placement builds the source→cell affine matrix for a transform.
func placement(sw, sh, cw, ch float64, t params.Values) f64.Aff3 {
	theta := t.Float("rotation", 0) * math.Pi / 180
	cos, sin := math.Cos(theta), math.Sin(theta)
	// Bounding box of the rotated source.
	rw := math.Abs(cos)*sw + math.Abs(sin)*sh
	rh := math.Abs(sin)*sw + math.Abs(cos)*sh

	sx, sy := cw/rw, ch/rh
	switch t.String("fit", FitCover) {
	case FitCover:
		s := math.Max(sx, sy)
		sx, sy = s, s
	case FitContain:
		s := math.Min(sx, sy)
		sx, sy = s, s
	}
	z := t.Float("zoom", 100) / 100
	sx, sy = sx*z, sy*z

	fx, fy := 1.0, 1.0
	if t.Bool("flipH", false) {
		fx = -1
	}
	if t.Bool("flipV", false) {
		fy = -1
	}
	tx := cw/2 + t.Float("offsetX", 0)/100*cw/2
	ty := ch/2 + t.Float("offsetY", 0)/100*ch/2

	m := f64.Aff3{1, 0, -sw / 2, 0, 1, -sh / 2}     // center source at origin
	m = mul(f64.Aff3{fx, 0, 0, 0, fy, 0}, m)        // flip
	m = mul(f64.Aff3{cos, -sin, 0, sin, cos, 0}, m) // rotate (clockwise, y-down)
	m = mul(f64.Aff3{sx, 0, 0, 0, sy, 0}, m)        // scale
	return mul(f64.Aff3{1, 0, tx, 0, 1, ty}, m)     // move to cell center + pan
}

// mul returns a·b (apply b first, then a).
func mul(a, b f64.Aff3) f64.Aff3 {
	return f64.Aff3{
		a[0]*b[0] + a[1]*b[3], a[0]*b[1] + a[1]*b[4], a[0]*b[2] + a[1]*b[5] + a[2],
		a[3]*b[0] + a[4]*b[3], a[3]*b[1] + a[4]*b[4], a[3]*b[2] + a[4]*b[5] + a[5],
	}
}

func fillRGBA(img *image.RGBA, c params.RGB) {
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = c.R, c.G, c.B, 255
	}
}

// toNRGBA un-premultiplies an RGBA image.
func toNRGBA(src *image.RGBA) *image.NRGBA {
	out := image.NewNRGBA(src.Rect)
	for i := 0; i < len(src.Pix); i += 4 {
		a := src.Pix[i+3]
		switch a {
		case 0:
		case 255:
			copy(out.Pix[i:i+4], src.Pix[i:i+4])
		default:
			out.Pix[i] = uint8(uint32(src.Pix[i]) * 255 / uint32(a))
			out.Pix[i+1] = uint8(uint32(src.Pix[i+1]) * 255 / uint32(a))
			out.Pix[i+2] = uint8(uint32(src.Pix[i+2]) * 255 / uint32(a))
			out.Pix[i+3] = a
		}
	}
	return out
}

// edgeDistance returns a function giving the signed distance (in pixels)
// from a pixel center to the cell's cut outline: negative inside, positive
// outside. The image covers the cell grown by its bleed, so the outline is
// centered with a bleed-wide margin.
func edgeDistance(cell layout.Cell, w, h int, pxPerPt float64) func(x, y int) float64 {
	cx, cy := float64(w)/2, float64(h)/2
	hw, hh := cell.Rect.W*pxPerPt/2, cell.Rect.H*pxPerPt/2
	switch cell.Shape {
	case layout.ShapeEllipse:
		return func(x, y int) float64 {
			nx, ny := (float64(x)+0.5-cx)/hw, (float64(y)+0.5-cy)/hh
			k := math.Hypot(nx, ny)
			grad := math.Hypot(nx/hw, ny/hh)
			if grad == 0 {
				return -math.Min(hw, hh)
			}
			return (k - 1) * k / grad
		}
	case layout.ShapeHexagon:
		pts := cell.Points
		if pts == nil {
			pts = cell.Polygon()
		}
		ox, oy := cell.Rect.X-cell.Bleed, cell.Rect.Y-cell.Bleed
		v := make([][2]float64, len(pts))
		for i, p := range pts {
			v[i] = [2]float64{(p[0] - ox) * pxPerPt, (p[1] - oy) * pxPerPt}
		}
		return func(x, y int) float64 { return polygonSDF(float64(x)+0.5, float64(y)+0.5, v) }
	}
	r := 0.0
	if cell.Shape == layout.ShapeRounded {
		r = math.Min(cell.Radius*pxPerPt, math.Min(hw, hh))
	}
	return func(x, y int) float64 { // rounded-rectangle SDF; r=0 is a plain rectangle
		qx := math.Abs(float64(x)+0.5-cx) - (hw - r)
		qy := math.Abs(float64(y)+0.5-cy) - (hh - r)
		return math.Hypot(math.Max(qx, 0), math.Max(qy, 0)) + math.Min(math.Max(qx, qy), 0) - r
	}
}

// polygonSDF is the exact signed distance to a simple polygon.
func polygonSDF(px, py float64, v [][2]float64) float64 {
	n := len(v)
	dx, dy := px-v[0][0], py-v[0][1]
	d := dx*dx + dy*dy
	sign := 1.0
	for i, j := 0, n-1; i < n; j, i = i, i+1 {
		ex, ey := v[j][0]-v[i][0], v[j][1]-v[i][1]
		wx, wy := px-v[i][0], py-v[i][1]
		t := clamp01((wx*ex + wy*ey) / (ex*ex + ey*ey))
		bx, by := wx-ex*t, wy-ey*t
		d = math.Min(d, bx*bx+by*by)
		c1, c2, c3 := py >= v[i][1], py < v[j][1], ex*wy > ey*wx
		if (c1 && c2 && c3) || (!c1 && !c2 && !c3) {
			sign = -sign
		}
	}
	return sign * math.Sqrt(d)
}

func clamp01(v float64) float64 { return math.Max(0, math.Min(1, v)) }

// applyMask clips the image to the cell's shape grown by the bleed, with
// anti-aliased edges.
func applyMask(img *image.NRGBA, cell layout.Cell, dist func(x, y int) float64, bleedPx float64) {
	if cell.Shape == layout.ShapeRect || cell.Shape == "" {
		return // the image is already the (grown) rectangle
	}
	w := img.Rect.Dx()
	imgutil.ParallelRows(img.Rect.Dy(), func(y0, y1 int) {
		for y := y0; y < y1; y++ {
			for x := 0; x < w; x++ {
				cov := 0.5 - (dist(x, y) - bleedPx)
				if cov >= 1 {
					continue
				}
				i := y*img.Stride + x*4 + 3
				img.Pix[i] = uint8(float64(img.Pix[i])*clamp01(cov) + 0.5)
			}
		}
	})
}

// drawBorder paints an anti-aliased band from widthPx inside the cut line
// out through the bleed, composited over the sticker.
func drawBorder(img *image.NRGBA, dist func(x, y int) float64, bleedPx, widthPx float64, c params.RGB) {
	if widthPx <= 0 {
		return
	}
	w, h := img.Rect.Dx(), img.Rect.Dy()
	br, bg, bb := float64(c.R), float64(c.G), float64(c.B)
	imgutil.ParallelRows(h, func(y0, y1 int) {
		for y := y0; y < y1; y++ {
			for x := 0; x < w; x++ {
				d := dist(x, y)
				if d < -widthPx-1 || d > bleedPx+1 { // fast skip away from the band
					continue
				}
				cov := clamp01(0.5-(d-bleedPx)) * clamp01(d+widthPx+0.5)
				if cov <= 0 {
					continue
				}
				p := img.Pix[y*img.Stride+x*4:]
				da := float64(p[3]) / 255
				oa := cov + da*(1-cov)
				if oa <= 0 {
					continue
				}
				k := da * (1 - cov)
				p[0] = uint8((br*cov+float64(p[0])*k)/oa + 0.5)
				p[1] = uint8((bg*cov+float64(p[1])*k)/oa + 0.5)
				p[2] = uint8((bb*cov+float64(p[2])*k)/oa + 0.5)
				p[3] = uint8(oa*255 + 0.5)
			}
		}
	})
}

// ComposePage paints sticker images (at their bleed rects) and black marks
// onto a full page image at pxPerPt. Used by raster
// exporters (PNG/JPEG). bg may be nil for a transparent page.
func ComposePage(pageW, pageH, pxPerPt float64, bg *params.RGB, rects []layout.Rect, imgs []*image.NRGBA, marks []layout.Rect) *image.RGBA {
	w, h := max(1, int(math.Round(pageW*pxPerPt))), max(1, int(math.Round(pageH*pxPerPt)))
	page := image.NewRGBA(image.Rect(0, 0, w, h))
	if bg != nil {
		fillRGBA(page, *bg)
	}
	for i, img := range imgs {
		if img == nil {
			continue
		}
		r := rects[i]
		at := image.Pt(int(math.Round(r.X*pxPerPt)), int(math.Round(r.Y*pxPerPt)))
		draw.Draw(page, img.Rect.Add(at), img, image.Point{}, draw.Over)
	}
	black := image.NewUniform(color.Black)
	for _, m := range marks {
		r := image.Rect(int(math.Round(m.X*pxPerPt)), int(math.Round(m.Y*pxPerPt)),
			int(math.Round((m.X+m.W)*pxPerPt)), int(math.Round((m.Y+m.H)*pxPerPt)))
		if r.Dx() == 0 {
			r.Max.X++
		}
		if r.Dy() == 0 {
			r.Max.Y++
		}
		draw.Draw(page, r, black, image.Point{}, draw.Src)
	}
	return page
}
