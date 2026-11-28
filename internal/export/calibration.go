package export

import (
	"fmt"
	"io"
	"math"
	"strings"

	"sheetsmith/internal/export/pdfdoc"
)

// The printer alignment test page: a one-page PDF on the sheet's paper size
// with marks at known distances from the paper edges, used to measure how
// far off-center a printer prints and to check it prints at 100% scale.
//
//   - Corner crosses at Edge (1 in, or ½ in on small paper) from both
//     nearby edges, for measuring with a ruler.
//   - A cross at the page center.
//   - Two fold scales: fold the sheet in half and the crease, which is the
//     true center of the paper, lands on the scale at the print's error.
//     The scales are labelled so the reading says which way the print is
//     off, and by how much, in mm (one side) and inches (the other).
//   - Scale-check lines (100 mm and 4 in, or shorter on small paper) across
//     and down the page.
//   - A dashed frame 5 mm inside the paper edge, which shows where the
//     printer's unprintable margins are.
//
// Everything is shifted by the printer's current alignment offsets, like a
// real print, so after correcting the offsets a second test page should
// read zero.

// CalibrationInfo is printed on the test page.
type CalibrationInfo struct {
	Printer string // "" when printing from the PDF viewer
	Paper   string // e.g. "US Letter (8.5 × 11 in), portrait"
	// OffsetX and OffsetY are the alignment offsets the page is printed with
	// (points; positive = right / down), the same as the exporters' options.
	OffsetX, OffsetY float64
}

const inch = 72.0

// Fold scale range and tick sizes.
const (
	foldRange  = 10 * mm // ± from zero
	tickShort  = 1.5 * mm
	tickMid    = 2.5 * mm
	tickLong   = 4 * mm
	crossArm0  = 12 * mm // corner cross arm length on large paper
	frameInset = 5 * mm
)

type calLine struct{ X1, Y1, X2, Y2, W float64 }

type calCircle struct{ X, Y, R, W float64 }

type calText struct {
	X, Y     float64
	Font     pdfdoc.Font
	Size     float64
	Align    pdfdoc.Align
	Vertical bool
	Gray     uint8
	S        string
}

// box returns the text's approximate bounding box (cap height above the
// baseline, a little descent below).
func (t calText) box() (x, y, w, h float64) {
	l := pdfdoc.TextWidth(t.Font, t.Size, t.S)
	asc, desc := 0.75*t.Size, 0.22*t.Size
	start := 0.0
	switch t.Align {
	case pdfdoc.Center:
		start = -l / 2
	case pdfdoc.Right:
		start = -l
	}
	if t.Vertical { // reads upward; glyph tops point left
		return t.X - asc, t.Y - start - l, asc + desc, l
	}
	return t.X + start, t.Y - asc, l, asc + desc
}

// Ruler is a scale-check line of a known length.
type Ruler struct {
	Label          string
	X1, Y1, X2, Y2 float64
}

// Length returns the ruler's length in points.
func (r Ruler) Length() float64 { return math.Hypot(r.X2-r.X1, r.Y2-r.Y1) }

// CalibrationPage is the test page's geometry, in points from the paper's
// top-left corner, before the alignment offset is applied.
type CalibrationPage struct {
	W, H float64
	// Edge is the corner crosses' distance from the nearby edges.
	Edge    float64
	Crosses [4][2]float64 // corner cross centers: TL, TR, BL, BR
	Center  [2]float64
	// HScale and VScale are the zero points of the fold scales. HScale is
	// on the vertical center line (read with a left-onto-right fold),
	// VScale on the horizontal one (read with a top-onto-bottom fold).
	HScale, VScale [2]float64
	Rulers         []Ruler

	lines   []calLine
	circles []calCircle
	texts   []calText
	dashed  [][4]float64 // dashed rectangles: x, y, w, h
}

// fmtMM formats points as millimeters, e.g. "25.4 mm".
func fmtMM(pt float64) string {
	return strings.TrimSuffix(strings.TrimRight(fmt.Sprintf("%.1f", pt/mm), "0"), ".") + " mm"
}

// fmtIn formats points as inches, using ½ and ¼ where they fit exactly.
func fmtIn(pt float64) string {
	v := pt / inch
	whole, frac := math.Modf(v)
	f := map[float64]string{0.5: "½", 0.25: "¼", 0.75: "¾"}[math.Round(frac*100)/100]
	switch {
	case math.Abs(frac) < 1e-6:
		return fmt.Sprintf("%g in", whole)
	case f != "" && whole == 0:
		return f + " in"
	case f != "":
		return fmt.Sprintf("%g%s in", whole, f)
	}
	return fmt.Sprintf("%.3g in", v)
}

// fmtOffset describes an alignment offset in both units, e.g. "+1.5 mm (0.059 in)".
func fmtOffset(pt float64) string {
	if math.Abs(pt) < 0.005 {
		return "0"
	}
	return fmt.Sprintf("%+.1f mm (%+.3f in)", pt/mm, pt/inch)
}

// rulerSizes picks the longest scale-check pair that fits in space points.
func rulerSizes(space float64) (metric, imperial float64, ok bool) {
	for _, p := range [][2]float64{{100 * mm, 4 * inch}, {50 * mm, 2 * inch}, {25 * mm, 1 * inch}} {
		if math.Max(p[0], p[1]) <= space {
			return p[0], p[1], true
		}
	}
	return 0, 0, false
}

// NewCalibrationPage lays out the test page for a w × h point sheet.
func NewCalibrationPage(w, h float64, info CalibrationInfo) *CalibrationPage {
	c := &CalibrationPage{W: w, H: h, Edge: inch}
	if w < 180*mm || h < 180*mm {
		c.Edge = inch / 2 // smaller paper: A5, A6, photo sizes
	}
	e := c.Edge
	arm := math.Min(crossArm0, e-frameInset-1*mm)
	cx, cy := w/2, h/2
	c.Center = [2]float64{cx, cy}
	c.Crosses = [4][2]float64{{e, e}, {w - e, e}, {e, h - e}, {w - e, h - e}}

	// Printable-area frame.
	c.dashed = append(c.dashed, [4]float64{frameInset, frameInset, w - 2*frameInset, h - 2*frameInset})
	c.text(cx, frameInset+2.5*mm, pdfdoc.Helvetica, 5, pdfdoc.Center, 110,
		"Dashed frame: 5 mm from the paper edge. Any part missing is outside the printer's printable area.")

	// Corner crosses, labelled with their distance from the edges.
	dist := fmtMM(e) + " = " + fmtIn(e)
	for i, p := range c.Crosses {
		c.cross(p[0], p[1], arm, 0.5)
		c.circles = append(c.circles, calCircle{p[0], p[1], 1.5 * mm, 0.35})
		left, top := i%2 == 0, i < 2
		x, al := p[0]+2*mm, pdfdoc.Left
		if !left {
			x, al = p[0]-2*mm, pdfdoc.Right
		}
		y1, y2 := p[1]+5*mm, p[1]+5*mm+7
		if !top {
			y1, y2 = p[1]-4*mm-7, p[1]-4*mm
		}
		c.text(x, y1, pdfdoc.HelveticaBold, 6, al, 0, dist)
		c.text(x, y2, pdfdoc.Helvetica, 5.5, al, 60, "from both edges")
	}

	// Center cross.
	c.cross(cx, cy, 8*mm, 0.5)
	c.circles = append(c.circles, calCircle{cx, cy, 2 * mm, 0.35})
	c.text(cx-2*mm, cy-2*mm, pdfdoc.Helvetica, 5.5, pdfdoc.Right, 60, "page center")

	// Fold scales.
	c.HScale = [2]float64{cx, cy - 24*mm}
	c.VScale = [2]float64{cx + 32*mm, cy}
	if c.VScale[0]+22*mm > w-frameInset { // narrow paper: keep it on the page
		c.VScale[0] = w - frameInset - 22*mm
	}
	c.foldScale(c.HScale[0], c.HScale[1], false)
	c.foldScale(c.VScale[0], c.VScale[1], true)

	// Scale-check rulers: across the page below the center, and down the
	// page between the corner crosses on the left and right.
	if m, i, ok := rulerSizes(w - 2*e); ok {
		y := cy + 34*mm
		c.ruler(Ruler{fmtMM(m), cx - m/2, y, cx + m/2, y}, 10*mm, 5*mm)
		y += 16 * mm
		c.ruler(Ruler{fmtIn(i), cx - i/2, y, cx + i/2, y}, inch/2, inch/4)
	}
	if m, i, ok := rulerSizes(h - 2*e - 2*(arm+6*mm)); ok {
		c.ruler(Ruler{fmtMM(m), e, cy + m/2, e, cy - m/2}, 10*mm, 5*mm)
		c.ruler(Ruler{fmtIn(i), w - e, cy + i/2, w - e, cy - i/2}, inch/2, inch/4)
	}

	c.instructions(info, e+arm+3*mm, c.HScale[1]-14*mm)
	return c
}

func (c *CalibrationPage) line(x1, y1, x2, y2, w float64) {
	c.lines = append(c.lines, calLine{x1, y1, x2, y2, w})
}

func (c *CalibrationPage) cross(x, y, arm, w float64) {
	c.line(x-arm, y, x+arm, y, w)
	c.line(x, y-arm, x, y+arm, w)
}

func (c *CalibrationPage) text(x, y float64, f pdfdoc.Font, size float64, al pdfdoc.Align, gray uint8, s string) {
	c.texts = append(c.texts, calText{X: x, Y: y, Font: f, Size: size, Align: al, Gray: gray, S: s})
}

func (c *CalibrationPage) vtext(x, y float64, f pdfdoc.Font, size float64, al pdfdoc.Align, gray uint8, s string) {
	c.texts = append(c.texts, calText{X: x, Y: y, Font: f, Size: size, Align: al, Vertical: true, Gray: gray, S: s})
}

// foldScale draws a ±10 mm scale with its zero at (x, y): millimeters on
// one side of the axis and 1/32 inches on the other. Horizontal scales are
// read with a vertical crease, vertical ones with a horizontal crease.
func (c *CalibrationPage) foldScale(x, y float64, vertical bool) {
	// along/across map scale coordinates (t along the axis, s across it,
	// positive = the mm side) to the page.
	pt := func(t, s float64) (float64, float64) {
		if vertical {
			return x + s, y + t
		}
		return x + t, y + s
	}
	tick := func(t, s0, s1, w float64) {
		x1, y1 := pt(t, s0)
		x2, y2 := pt(t, s1)
		c.line(x1, y1, x2, y2, w)
	}
	label := func(t, s float64, str string) {
		lx, ly := pt(t, s)
		al := pdfdoc.Center
		if vertical {
			ly += 1.8 // optical centering on the tick
			if s < 0 {
				al = pdfdoc.Right
			} else {
				al = pdfdoc.Left
			}
		}
		c.text(lx, ly, pdfdoc.Helvetica, 5, al, 0, str)
	}
	x1, y1 := pt(-foldRange-1*mm, 0)
	x2, y2 := pt(foldRange+1*mm, 0)
	c.line(x1, y1, x2, y2, 0.5)
	tick(0, -tickLong-1*mm, tickLong+1*mm, 0.6) // zero

	// Millimeters: every 0.5 mm, labelled every 2 mm.
	for i := -20; i <= 20; i++ {
		if i == 0 {
			continue
		}
		t := float64(i) * 0.5 * mm
		l := tickShort
		switch {
		case i%10 == 0:
			l = tickLong
		case i%2 == 0:
			l = tickMid
		}
		tick(t, 0, l, 0.3)
		if i%4 == 0 {
			if vertical {
				label(t, tickLong+0.8*mm, fmt.Sprint(abs(i/2)))
			} else {
				label(t, tickLong+2.4*mm, fmt.Sprint(abs(i/2)))
			}
		}
	}
	// Inches: every 1/32 in, labelled every 1/8 in.
	for i := -12; i <= 12; i++ {
		if i == 0 {
			continue
		}
		t := float64(i) * inch / 32
		l := tickShort
		switch {
		case i%4 == 0:
			l = tickLong
		case i%2 == 0:
			l = tickMid
		}
		tick(t, 0, -l, 0.3)
		if i%4 == 0 {
			label(t, -tickLong-0.8*mm, map[int]string{1: "1/8", 2: "1/4", 3: "3/8"}[abs(i/4)])
		}
	}

	// Unit names at the positive end, and which way the print is off on
	// each side. Print too far right/low puts the true center (the crease)
	// on the negative (left/top) side.
	const dirSize = 6
	if vertical {
		ex, ey := pt(foldRange+1*mm, 0)
		c.text(ex+1*mm, ey+3*mm+1.5, pdfdoc.Helvetica, 5, pdfdoc.Left, 0, "mm")
		c.text(ex-1*mm, ey+3*mm+1.5, pdfdoc.Helvetica, 5, pdfdoc.Right, 0, "in")
		top := y - foldRange - 3*mm
		c.text(x, top-dirSize-1, pdfdoc.HelveticaBold, dirSize, pdfdoc.Center, 0, "Crease here:")
		c.text(x, top, pdfdoc.HelveticaBold, dirSize, pdfdoc.Center, 0, "print is too LOW")
		bottom := y + foldRange + 7*mm + dirSize
		c.text(x, bottom, pdfdoc.HelveticaBold, dirSize, pdfdoc.Center, 0, "Crease here:")
		c.text(x, bottom+dirSize+1, pdfdoc.HelveticaBold, dirSize, pdfdoc.Center, 0, "print is too HIGH")
		c.text(x, bottom+2*dirSize+5, pdfdoc.Helvetica, 5.5, pdfdoc.Center, 60, "Fold top edge onto bottom edge")
		c.text(x, bottom+3*dirSize+5, pdfdoc.Helvetica, 5.5, pdfdoc.Center, 60, "and read the crease here.")
		return
	}
	ex, ey := pt(foldRange+1*mm, 0)
	c.text(ex+1*mm, ey+tickMid+1.4, pdfdoc.Helvetica, 5, pdfdoc.Left, 0, "mm")
	c.text(ex+1*mm, ey-tickMid+0.6, pdfdoc.Helvetica, 5, pdfdoc.Left, 0, "in")
	lx := x - foldRange - 2*mm
	c.text(lx, y-1, pdfdoc.HelveticaBold, dirSize, pdfdoc.Right, 0, "Crease here: print")
	c.text(lx, y+dirSize, pdfdoc.HelveticaBold, dirSize, pdfdoc.Right, 0, "is too far RIGHT")
	rx := x + foldRange + 6*mm
	c.text(rx, y-1, pdfdoc.HelveticaBold, dirSize, pdfdoc.Left, 0, "Crease here: print")
	c.text(rx, y+dirSize, pdfdoc.HelveticaBold, dirSize, pdfdoc.Left, 0, "is too far LEFT")
	c.text(x, y-tickLong-4*mm, pdfdoc.Helvetica, 5.5, pdfdoc.Center, 60, "Fold left edge onto right edge and read the crease here.")
}

func abs(i int) int {
	if i < 0 {
		return -i
	}
	return i
}

// ruler draws a scale-check line with end ticks, ticks every major and
// minor step, and its length as a label.
func (c *CalibrationPage) ruler(r Ruler, major, minor float64) {
	c.Rulers = append(c.Rulers, r)
	length := r.Length()
	ux, uy := (r.X2-r.X1)/length, (r.Y2-r.Y1)/length // along
	nx, ny := uy, -ux                                // across (up for a left-to-right ruler)
	vertical := r.X1 == r.X2
	if vertical {
		nx, ny = 1, 0 // ticks point right of the line
		if r.X1 > c.W/2 {
			nx = -1
		}
	}
	c.line(r.X1, r.Y1, r.X2, r.Y2, 0.5)
	at := func(d, s0, s1, w float64) {
		px, py := r.X1+ux*d, r.Y1+uy*d
		c.line(px+nx*s0, py+ny*s0, px+nx*s1, py+ny*s1, w)
	}
	at(0, -3*mm, 3*mm, 0.5)
	at(length, -3*mm, 3*mm, 0.5)
	n := int(math.Round(length / minor))
	for k := 1; k < n; k++ {
		d := float64(k) * minor
		l := 1.2 * mm
		if math.Abs(math.Mod(d+1e-6, major)) < 1e-3 {
			l = 2 * mm
		}
		at(d, 0, l, 0.3)
	}
	label := r.Label + " end to end: check with a ruler"
	if vertical {
		// Reads upward next to the line, on the tick side.
		mx, my := r.X1, (r.Y1+r.Y2)/2
		if nx > 0 {
			c.vtext(mx+3*mm+4.5, my, pdfdoc.HelveticaBold, 6, pdfdoc.Center, 0, label)
		} else {
			c.vtext(mx-3*mm, my, pdfdoc.HelveticaBold, 6, pdfdoc.Center, 0, label)
		}
		return
	}
	c.text((r.X1+r.X2)/2, r.Y1-4*mm, pdfdoc.HelveticaBold, 6, pdfdoc.Center, 0, label)
}

// instructions fills the band between the top corner crosses and the
// horizontal fold scale with the title and how to use the page, shrinking
// the text (and finally dropping the steps) on small paper.
func (c *CalibrationPage) instructions(info CalibrationInfo, top, bottom float64) {
	left, right := c.Edge+8*mm, c.W-c.Edge-8*mm
	width := right - left
	printer := info.Printer
	if printer == "" {
		printer = "(printed from the PDF viewer)"
	}
	meta := fmt.Sprintf("Printer: %s. Paper: %s. Printed at 100%% with Shift right %s, Shift down %s.",
		strings.ReplaceAll(printer, "_", " "), info.Paper, fmtOffset(info.OffsetX), fmtOffset(info.OffsetY))
	d := fmtMM(c.Edge) + " (" + fmtIn(c.Edge) + ")"
	steps := []string{
		"1. Check the scale. The lines below must measure exactly what they say. If they don't, the printer is scaling the page: turn off “fit to page” (choose Actual size / 100%) and print again.",
		"2. Fold method (no ruler needed). Fold the sheet exactly in half, left edge onto right edge, and crease it. The crease is the center of the paper: read where it crosses the horizontal scale, in mm or inches. The words beside the scale say which way the print is off. Then fold top edge onto bottom edge and read the vertical scale the same way.",
		"3. Ruler method. Each corner cross should be " + d + " from both nearby edges. Farther than that from the left edge means the print is too far right by the difference; farther from the top edge means it is too low.",
		"4. In Sheetsmith: Print › Printer alignment › Enter Measurements, with this printer selected. Print this page again to check: the creases should then land on 0.",
	}
	for _, size := range []float64{7.5, 7, 6.5, 6, 5.5, 5} {
		titleSize := size + 4
		lead := size * 1.3
		var block []calText
		y := top + titleSize
		block = append(block, calText{X: c.W / 2, Y: y, Font: pdfdoc.HelveticaBold, Size: titleSize, Align: pdfdoc.Center, S: "Sheetsmith printer alignment test page"})
		y += lead + 2
		for _, l := range pdfdoc.Wrap(pdfdoc.Helvetica, size, width, meta) {
			block = append(block, calText{X: c.W / 2, Y: y, Font: pdfdoc.Helvetica, Size: size, Align: pdfdoc.Center, Gray: 60, S: l})
			y += lead
		}
		head := len(block)
		y += lead / 2
		for _, s := range steps {
			for _, l := range pdfdoc.Wrap(pdfdoc.Helvetica, size, width, s) {
				block = append(block, calText{X: left, Y: y, Font: pdfdoc.Helvetica, Size: size, S: l})
				y += lead
			}
			y += lead / 4
		}
		if y-lead <= bottom {
			c.texts = append(c.texts, block...)
			return
		}
		if size == 5 { // still too small: keep the title and settings
			c.texts = append(c.texts, block[:head]...)
			c.texts = append(c.texts, calText{X: c.W / 2, Y: block[head-1].Y + lead, Font: pdfdoc.Helvetica, Size: size, Align: pdfdoc.Center,
				S: "How to read this page: see Printer alignment in Sheetsmith's Print dialog."})
		}
	}
}

// Draw renders the page into a PDF document, shifted by (ox, oy).
func (c *CalibrationPage) Draw(doc *pdfdoc.Doc, ox, oy float64) {
	page := doc.AddPage(c.W, c.H)
	for _, d := range c.dashed {
		x, y, w, h := d[0]+ox, d[1]+oy, d[2], d[3]
		page.BeginPath().MoveTo(x, y).LineTo(x+w, y).LineTo(x+w, y+h).LineTo(x, y+h).Close().Stroke(0.4, 120, 120, 120, []float64{3, 2})
	}
	for _, l := range c.lines {
		page.BeginPath().MoveTo(l.X1+ox, l.Y1+oy).LineTo(l.X2+ox, l.Y2+oy).Stroke(l.W, 0, 0, 0, nil)
	}
	for _, ci := range c.circles {
		page.BeginPath().Circle(ci.X+ox, ci.Y+oy, ci.R).Stroke(ci.W, 0, 0, 0, nil)
	}
	for _, t := range c.texts {
		page.Text(t.X+ox, t.Y+oy, t.Font, t.Size, t.Align, t.Vertical, t.Gray, t.Gray, t.Gray, t.S)
	}
	page.Finish()
}

// WriteCalibrationPDF writes the printer alignment test page for a
// w × h point sheet, shifted by the alignment offsets in info.
func WriteCalibrationPDF(out io.Writer, w, h float64, info CalibrationInfo) error {
	doc := pdfdoc.New()
	NewCalibrationPage(w, h, info).Draw(doc, info.OffsetX, info.OffsetY)
	_, err := doc.WriteTo(out)
	return err
}
