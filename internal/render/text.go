package render

import (
	"image"
	"math"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/image/font"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/f64"
	"golang.org/x/image/math/fixed"
	"golang.org/x/image/vector"

	"sheetsmith/internal/fonts"
	"sheetsmith/internal/imgutil"
	"sheetsmith/internal/params"
)

// Text stickers: lines of text drawn from the font outlines straight into the
// cell at the output resolution (so they are as sharp at 600 DPI as on
// screen), then put through the same steps as an image: adjustments,
// die-cut outline, background, shape mask and border.

// Text is a sticker's text layer. A sticker with Text and no source image is
// a text sticker; with both, the text is drawn over the image.
type Text struct {
	Text string `json:"text"`
	// Font is a family name ("Go", "DejaVu Sans"…). Families that aren't
	// installed fall back to fonts.DefaultFamily.
	Font  string        `json:"font"`
	Style params.Values `json:"style"` // see TextSpecs
}

// Sizing modes.
const (
	SizeFixed  = "fixed"
	SizeShrink = "shrink"
	SizeFill   = "fit"
)

// TextSpecs are the text style controls (shown in the Text panel).
func TextSpecs() []params.Spec {
	return []params.Spec{
		params.Select("sizing", "Size", SizeShrink,
			params.Opt(SizeFixed, "Fixed"),
			params.Opt(SizeShrink, "Shrink to fit"),
			params.Opt(SizeFill, "Fill cell"),
		).WithGroup("Style").WithHelp("Shrink to fit keeps the font size unless the text is too long for the cell; Fill cell makes it as large as fits"),
		params.Slider("size", "Font size", 4, 300, 24, 0.5).WithUnit("pt").WithGroup("Style").ShownWhen("sizing", SizeFixed, SizeShrink),
		params.Toggle("bold", "Bold", false).WithGroup("Style"),
		params.Toggle("italic", "Italic", false).WithGroup("Style"),
		params.Color("color", "Color", "#000000").WithGroup("Style"),
		params.Select("align", "Align", "center",
			params.Opt("left", "Left"), params.Opt("center", "Center"), params.Opt("right", "Right"),
		).WithGroup("Paragraph"),
		params.Select("valign", "Vertical", "middle",
			params.Opt("top", "Top"), params.Opt("middle", "Middle"), params.Opt("bottom", "Bottom"),
		).WithGroup("Paragraph"),
		params.Slider("lineSpacing", "Line spacing", 50, 300, 100, 5).WithUnit("%").WithGroup("Paragraph"),
		params.Toggle("wrap", "Wrap long lines", true).WithGroup("Paragraph"),
		params.Length("padding", "Padding", 0, 72, 4).WithGroup("Paragraph").WithHelp("Space kept free inside the cell edge"),
		params.Toggle("outline", "Outline", false).WithGroup("Outline"),
		params.Color("outlineColor", "Outline color", "#ffffff").WithGroup("Outline").ShownWhen("outline", "true"),
		params.Length("outlineWidth", "Outline width", 0.25, 18, 1.5).WithGroup("Outline").ShownWhen("outline", "true"),
	}
}

// NewText returns a text layer with the default style.
func NewText(s string) *Text {
	return &Text{Text: s, Font: fonts.DefaultFamily, Style: params.Defaults(TextSpecs())}
}

// Clone deep-copies the text layer (nil stays nil).
func (t *Text) Clone() *Text {
	if t == nil {
		return nil
	}
	c := *t
	c.Style = t.Style.Clone()
	return &c
}

// Normalize repairs missing or invalid values (e.g. from an older file).
// The font family is kept even if it isn't installed here.
func (t *Text) Normalize() {
	t.Font = strings.TrimSpace(t.Font)
	if t.Font == "" {
		t.Font = fonts.DefaultFamily
	}
	t.Text = strings.ReplaceAll(strings.ReplaceAll(t.Text, "\r\n", "\n"), "\r", "\n")
	t.Style = params.Normalize(TextSpecs(), t.Style)
}

// TextName is a display name for text: its first non-empty line, shortened.
func TextName(s string) string {
	for _, line := range strings.Split(s, "\n") {
		line = strings.Join(strings.Fields(line), " ")
		if line == "" {
			continue
		}
		if utf8.RuneCountInString(line) > 40 {
			r := []rune(line)
			line = strings.TrimSpace(string(r[:39])) + "…"
		}
		return line
	}
	return "Text"
}

// FontLibrary supplies the fonts text is drawn with.
var FontLibrary = fonts.Default()

// ---- shaping: runes -> glyphs with advances (in ems) ----

type tglyph struct {
	font  *sfnt.Font
	upem  float64
	idx   sfnt.GlyphIndex
	adv   float64 // advance, em
	kern  float64 // kerning with the previous glyph, em
	space bool
}

type shapedText struct {
	paras                   [][]tglyph
	ascent, descent, height float64 // primary font metrics, em
}

// shape maps every character to a glyph, from the primary font when it has
// one, else from the first fallback font that does.
func shape(text string, prim *sfnt.Font, fallbacks []*sfnt.Font) shapedText {
	var buf sfnt.Buffer
	upemOf := func(f *sfnt.Font) float64 { return float64(f.UnitsPerEm()) }
	ppem := func(f *sfnt.Font) fixed.Int26_6 { return fixed.Int26_6(f.UnitsPerEm()) << 6 }
	var st shapedText
	if m, err := prim.Metrics(&buf, ppem(prim), font.HintingNone); err == nil {
		u := upemOf(prim) * 64
		st.ascent, st.descent, st.height = float64(m.Ascent)/u, float64(m.Descent)/u, float64(m.Height)/u
	}
	if st.ascent <= 0 {
		st.ascent, st.descent = 0.8, 0.2
	}
	if st.height < st.ascent+st.descent {
		st.height = st.ascent + st.descent
	}
	lookup := func(r rune) (*sfnt.Font, sfnt.GlyphIndex) {
		if gi, err := prim.GlyphIndex(&buf, r); err == nil && gi != 0 {
			return prim, gi
		}
		for _, f := range fallbacks {
			if gi, err := f.GlyphIndex(&buf, r); err == nil && gi != 0 {
				return f, gi
			}
		}
		return prim, 0 // .notdef box
	}
	for _, para := range strings.Split(text, "\n") {
		var gs []tglyph
		for _, r := range para {
			tabs := 1
			if r == '\t' {
				r, tabs = ' ', 4
			}
			if unicode.IsControl(r) || r == '\u200b' || r == '\ufeff' {
				continue
			}
			space := unicode.IsSpace(r)
			if space {
				r = ' '
			}
			f, gi := lookup(r)
			adv, err := f.GlyphAdvance(&buf, gi, ppem(f), font.HintingNone)
			if err != nil {
				continue
			}
			g := tglyph{font: f, upem: upemOf(f), idx: gi, adv: float64(adv) / 64 / upemOf(f), space: space}
			if n := len(gs); n > 0 && gs[n-1].font == f {
				if k, err := f.Kern(&buf, gs[n-1].idx, gi, ppem(f), font.HintingNone); err == nil {
					g.kern = float64(k) / 64 / g.upem
				}
			}
			for range tabs {
				gs = append(gs, g)
			}
		}
		st.paras = append(st.paras, gs)
	}
	return st
}

type tline struct {
	glyphs []tglyph
	width  float64 // em
}

func lineWidth(gs []tglyph) float64 {
	w := 0.0
	for i, g := range gs {
		w += g.adv
		if i > 0 {
			w += g.kern
		}
	}
	return w
}

func trimSpaces(gs []tglyph) []tglyph {
	for len(gs) > 0 && gs[len(gs)-1].space {
		gs = gs[:len(gs)-1]
	}
	return gs
}

// lines breaks paragraphs into lines no wider than maxW ems (0 = no
// wrapping). Words are never split, so a long word can be wider.
func (st shapedText) lines(maxW float64) []tline {
	var out []tline
	for _, para := range st.paras {
		if maxW <= 0 {
			gs := trimSpaces(para)
			out = append(out, tline{gs, lineWidth(gs)})
			continue
		}
		var cur []tglyph
		hasWord := false
		for i := 0; i < len(para); {
			// The next run of spaces plus the word after it.
			j := i
			for j < len(para) && para[j].space {
				j++
			}
			k := j
			for k < len(para) && !para[k].space {
				k++
			}
			if hasWord && k > j && lineWidth(append(cur[:len(cur):len(cur)], para[i:k]...)) > maxW {
				cur = trimSpaces(cur)
				out = append(out, tline{cur, lineWidth(cur)})
				cur, i, hasWord = nil, j, false // the spaces at the break are dropped
				continue
			}
			cur = append(cur, para[i:k]...)
			hasWord = hasWord || k > j
			i = k
		}
		cur = trimSpaces(cur)
		out = append(out, tline{cur, lineWidth(cur)})
	}
	return out
}

// textLayout is text fitted into a box, in points.
type textLayout struct {
	lines []tline
	size  float64 // font size, pt
	lead  float64 // baseline-to-baseline distance, pt
	w, h  float64 // block size, pt
}

func (st shapedText) layout(size, availW, spacing float64, wrap bool) textLayout {
	maxW := 0.0
	if wrap && size > 0 {
		maxW = availW / size
	}
	ls := st.lines(maxW)
	l := textLayout{lines: ls, size: size, lead: st.height * spacing * size}
	for _, ln := range ls {
		l.w = math.Max(l.w, ln.width*size)
	}
	l.h = (st.ascent+st.descent)*size + float64(len(ls)-1)*l.lead
	return l
}

func (l textLayout) fits(availW, availH float64) bool {
	const eps = 1e-6
	return l.w <= availW+eps && l.h <= availH+eps
}

// fitText chooses the font size for the sizing mode and lays the text out.
func fitText(st shapedText, mode string, size, availW, availH, spacing float64, wrap bool) textLayout {
	at := func(s float64) textLayout { return st.layout(s, availW, spacing, wrap) }
	if mode == SizeFixed {
		return at(size)
	}
	if mode == SizeShrink {
		if l := at(size); l.fits(availW, availH) {
			return l
		}
	} else {
		size = availH / math.Max(st.ascent+st.descent, 0.1) // one line as tall as the box
	}
	lo, hi := 0.5, math.Max(size, 0.5)
	if l := at(hi); l.fits(availW, availH) {
		return l
	}
	for i := 0; i < 40 && hi-lo > 0.01; i++ {
		mid := (lo + hi) / 2
		if at(mid).fits(availW, availH) {
			lo = mid
		} else {
			hi = mid
		}
	}
	return at(lo)
}

// textStyle is a normalized style read once.
type textStyle struct {
	sizing                 string
	size, spacing, padding float64
	bold, italic, wrap     bool
	color, outlineColor    params.RGB
	align, valign          string
	outline                bool
	outlineWidth           float64
}

func readTextStyle(v params.Values) textStyle {
	v = params.Normalize(TextSpecs(), v)
	c, _ := params.ParseHexColor(v.String("color", "#000000"))
	oc, _ := params.ParseHexColor(v.String("outlineColor", "#ffffff"))
	return textStyle{
		sizing: v.String("sizing", SizeShrink), size: v.Float("size", 24),
		spacing: v.Float("lineSpacing", 100) / 100, padding: v.Float("padding", 4),
		bold: v.Bool("bold", false), italic: v.Bool("italic", false), wrap: v.Bool("wrap", true),
		color: c, outlineColor: oc, align: v.String("align", "center"), valign: v.String("valign", "middle"),
		outline: v.Bool("outline", false), outlineWidth: v.Float("outlineWidth", 1.5),
	}
}

// Synthetic styles for families without a bold or italic face.
const (
	fakeBoldEm = 0.022 // stroke growth on each side, em
	fakeSlant  = 0.2   // shear
)

// drawText draws a text layer onto dst. The content area is cw×ch pixels at
// (off, off); tr is the sticker's transform (rotation, flips, zoom, pan).
func drawText(dst *image.RGBA, txt *Text, tr params.Values, off, cw, ch, pxPerPt float64) {
	if strings.TrimSpace(txt.Text) == "" || cw <= 0 || ch <= 0 {
		return
	}
	st := readTextStyle(txt.Style)
	res := FontLibrary.Resolve(txt.Font, st.bold, st.italic)
	if res.Font == nil {
		return
	}
	shaped := shape(txt.Text, res.Font, FontLibrary.Fallbacks(st.bold, st.italic))

	// The text box is the content area, turned with the sticker for
	// quarter-turn rotations so text runs along the cell.
	boxW, boxH := cw/pxPerPt, ch/pxPerPt
	if r := math.Abs(math.Mod(tr.Float("rotation", 0), 180)); r > 45 && r < 135 {
		boxW, boxH = boxH, boxW
	}
	pad := st.padding
	if st.outline {
		pad += st.outlineWidth
	}
	availW, availH := math.Max(boxW-2*pad, 1), math.Max(boxH-2*pad, 1)
	if res.FakeBold {
		// Leave room for the synthetic stroke (estimated at the nominal size).
		availW = math.Max(availW-2*fakeBoldEm*st.size, 1)
	}
	l := fitText(shaped, st.sizing, st.size, availW, availH, st.spacing, st.wrap)
	if len(l.lines) == 0 || l.size <= 0 {
		return
	}

	// Box points -> cell pixels: same placement as an image of the box's size.
	pt := tr.Clone()
	pt["fit"] = FitContain
	m := placement(boxW*pxPerPt, boxH*pxPerPt, cw, ch, pt)
	m = mul(f64.Aff3{1, 0, off, 0, 1, off}, m)
	m = mul(m, f64.Aff3{pxPerPt, 0, 0, 0, pxPerPt, 0})

	top := pad
	switch st.valign {
	case "middle":
		top = pad + (availH-l.h)/2
	case "bottom":
		top = pad + availH - l.h
	}
	slant := 0.0
	if res.FakeItalic {
		slant = fakeSlant
	}

	w, h := dst.Rect.Dx(), dst.Rect.Dy()
	z := vector.NewRasterizer(w, h)
	var buf sfnt.Buffer
	baseline := top + shaped.ascent*l.size
	for _, ln := range l.lines {
		x := pad
		switch st.align {
		case "center":
			x = pad + (availW-ln.width*l.size)/2
		case "right":
			x = pad + availW - ln.width*l.size
		}
		for i, g := range ln.glyphs {
			if i > 0 {
				x += g.kern * l.size
			}
			if !g.space {
				k := l.size / g.upem
				// Glyph units (y down) -> box points, with optional slant.
				gm := mul(m, f64.Aff3{k, -slant * k, x, 0, k, baseline})
				addGlyph(z, &buf, g, gm)
			}
			x += g.adv * l.size
		}
		baseline += l.lead
	}
	mask := image.NewAlpha(image.Rect(0, 0, w, h))
	z.Draw(mask, mask.Bounds(), image.Opaque, image.Point{})

	// Scale of the box->pixel mapping (zoom), for widths given in points.
	scale := math.Hypot(m[0], m[3])
	cov := make([]float32, w*h)
	for i, a := range mask.Pix {
		cov[i] = float32(a) / 255
	}
	grow := 0.0
	if res.FakeBold {
		grow = fakeBoldEm * l.size * scale
	}
	var outline []float32
	if grow > 0.25 || st.outline {
		art := make([]bool, w*h)
		for i, c := range cov {
			art[i] = c >= 0.5
		}
		d := distanceTo(art, w, h)
		if grow > 0.25 {
			for i, dd := range d {
				cov[i] = max(cov[i], float32(clamp01(grow-dd+0.5)))
			}
		}
		if st.outline {
			ow := grow + st.outlineWidth*scale
			outline = make([]float32, w*h)
			for i, dd := range d {
				outline[i] = max(cov[i], float32(clamp01(ow-dd+0.5)))
			}
		}
	}
	if outline != nil {
		paintCoverage(dst, outline, st.outlineColor)
	}
	paintCoverage(dst, cov, st.color)
}

// addGlyph adds a glyph's outline, mapped through m, to the rasterizer.
func addGlyph(z *vector.Rasterizer, buf *sfnt.Buffer, g tglyph, m f64.Aff3) {
	segs, err := g.font.LoadGlyph(buf, g.idx, fixed.Int26_6(g.font.UnitsPerEm())<<6, nil)
	if err != nil {
		return
	}
	p := func(q fixed.Point26_6) (float32, float32) {
		x, y := float64(q.X)/64, float64(q.Y)/64
		return float32(m[0]*x + m[1]*y + m[2]), float32(m[3]*x + m[4]*y + m[5])
	}
	open := false
	for _, s := range segs {
		switch s.Op {
		case sfnt.SegmentOpMoveTo:
			if open {
				z.ClosePath()
			}
			z.MoveTo(p(s.Args[0]))
			open = true
		case sfnt.SegmentOpLineTo:
			z.LineTo(p(s.Args[0]))
		case sfnt.SegmentOpQuadTo:
			bx, by := p(s.Args[0])
			cx, cy := p(s.Args[1])
			z.QuadTo(bx, by, cx, cy)
		case sfnt.SegmentOpCubeTo:
			bx, by := p(s.Args[0])
			cx, cy := p(s.Args[1])
			dx, dy := p(s.Args[2])
			z.CubeTo(bx, by, cx, cy, dx, dy)
		}
	}
	if open {
		z.ClosePath()
	}
}

// paintCoverage composites a solid color with per-pixel coverage over a
// premultiplied image.
func paintCoverage(img *image.RGBA, cov []float32, c params.RGB) {
	w := img.Rect.Dx()
	cr, cg, cb := float32(c.R), float32(c.G), float32(c.B)
	imgutil.ParallelRows(img.Rect.Dy(), func(y0, y1 int) {
		for y := y0; y < y1; y++ {
			for x := 0; x < w; x++ {
				a := cov[y*w+x]
				if a <= 0 {
					continue
				}
				p := img.Pix[y*img.Stride+x*4 : y*img.Stride+x*4+4]
				k := 1 - a
				p[0] = uint8(cr*a + float32(p[0])*k + 0.5)
				p[1] = uint8(cg*a + float32(p[1])*k + 0.5)
				p[2] = uint8(cb*a + float32(p[2])*k + 0.5)
				p[3] = uint8(255*a + float32(p[3])*k + 0.5)
			}
		}
	})
}
