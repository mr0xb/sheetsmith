package export

import (
	"bytes"
	"context"
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"sheetsmith/internal/formats"
)

const in = 72.0

var testSheets = []struct {
	name string
	w, h float64
}{
	{"letter", 8.5 * in, 11 * in},
	{"letter-landscape", 11 * in, 8.5 * in},
	{"a4", 210 * mm, 297 * mm},
	{"a5", 148 * mm, 210 * mm},
	{"a6", 105 * mm, 148 * mm},
	{"photo-4x6", 4 * in, 6 * in},
	{"tabloid", 11 * in, 17 * in},
}

func near(a, b float64) bool { return math.Abs(a-b) < 1e-6 }

func TestCalibrationLandmarks(t *testing.T) {
	for _, s := range testSheets {
		c := NewCalibrationPage(s.w, s.h, CalibrationInfo{Printer: "Office", Paper: s.name})
		wantEdge := in
		if s.w < 180*mm || s.h < 180*mm {
			wantEdge = in / 2
		}
		if c.Edge != wantEdge {
			t.Errorf("%s: edge %v, want %v", s.name, c.Edge, wantEdge)
		}
		e := c.Edge
		want := [4][2]float64{{e, e}, {s.w - e, e}, {e, s.h - e}, {s.w - e, s.h - e}}
		if c.Crosses != want {
			t.Errorf("%s: crosses %v, want %v", s.name, c.Crosses, want)
		}
		if c.Center != [2]float64{s.w / 2, s.h / 2} {
			t.Errorf("%s: center %v", s.name, c.Center)
		}
		// The fold scales' zeros sit on the paper's center lines, where the creases fall.
		if !near(c.HScale[0], s.w/2) || !near(c.VScale[1], s.h/2) {
			t.Errorf("%s: fold scale zeros %v %v", s.name, c.HScale, c.VScale)
		}
		// Every cross has a horizontal and a vertical line through its center.
		for _, p := range append(c.Crosses[:], c.Center) {
			var hz, vt bool
			for _, l := range c.lines {
				hz = hz || near(l.Y1, p[1]) && near(l.Y2, p[1]) && l.X1 < p[0] && l.X2 > p[0]
				vt = vt || near(l.X1, p[0]) && near(l.X2, p[0]) && l.Y1 < p[1] && l.Y2 > p[1]
			}
			if !hz || !vt {
				t.Errorf("%s: no cross lines at %v", s.name, p)
			}
		}
		// Rulers: two across, two down, of exactly their labelled lengths.
		if len(c.Rulers) != 4 {
			t.Fatalf("%s: %d rulers", s.name, len(c.Rulers))
		}
		for _, r := range c.Rulers {
			var want float64
			switch r.Label {
			case "100 mm":
				want = 100 * mm
			case "50 mm":
				want = 50 * mm
			case "4 in":
				want = 4 * in
			case "2 in":
				want = 2 * in
			default:
				t.Errorf("%s: unexpected ruler %q", s.name, r.Label)
			}
			if !near(r.Length(), want) {
				t.Errorf("%s: ruler %q is %v pt, want %v", s.name, r.Label, r.Length(), want)
			}
		}
	}
	// Letter has room for the full-size rulers.
	c := NewCalibrationPage(8.5*in, 11*in, CalibrationInfo{})
	if c.Rulers[0].Label != "100 mm" || c.Rulers[1].Label != "4 in" || c.Rulers[2].Label != "100 mm" || c.Rulers[3].Label != "4 in" {
		t.Errorf("letter rulers %+v", c.Rulers)
	}
}

func TestFoldScaleTicks(t *testing.T) {
	c := NewCalibrationPage(8.5*in, 11*in, CalibrationInfo{})
	x0, y0 := c.HScale[0], c.HScale[1]
	// mm ticks hang below the horizontal scale's axis, inch ticks stand above it.
	hasTick := func(x, y, len float64) bool {
		for _, l := range c.lines {
			if near(l.X1, x) && near(l.X2, x) && near(l.Y1, y) && near(l.Y2, y+len) {
				return true
			}
		}
		return false
	}
	for _, mmv := range []float64{-10, -5, -1.5, 0.5, 1, 2, 5, 10} {
		l := tickShort
		if math.Mod(math.Abs(mmv), 5) == 0 {
			l = tickLong
		} else if math.Mod(math.Abs(mmv), 1) == 0 {
			l = tickMid
		}
		if !hasTick(x0+mmv*mm, y0, l) {
			t.Errorf("no %v mm tick", mmv)
		}
	}
	for _, n := range []float64{-12, -4, 1, 2, 8, 12} { // 32nds of an inch
		l := tickShort
		if math.Mod(math.Abs(n), 4) == 0 {
			l = tickLong
		} else if math.Mod(math.Abs(n), 2) == 0 {
			l = tickMid
		}
		if !hasTick(x0+n*in/32, y0, -l) {
			t.Errorf("no %v/32 in tick", n)
		}
	}
	// The vertical scale: mm ticks to the right of its axis.
	vx, vy := c.VScale[0], c.VScale[1]
	found := false
	for _, l := range c.lines {
		found = found || near(l.Y1, vy+3*mm) && near(l.Y2, vy+3*mm) && near(l.X1, vx) && near(l.X2, vx+tickMid)
	}
	if !found {
		t.Error("no 3 mm tick on the vertical scale")
	}
	// The direction words match the fold geometry: a print shifted right
	// puts the crease (the paper's true center) on the left half.
	var leftWord, topWord string
	for _, tx := range c.texts {
		if tx.Y > y0-8 && tx.Y < y0+8 && tx.X < x0 && strings.Contains(tx.S, "too far") {
			leftWord = tx.S
		}
		if tx.X == vx && tx.Y < vy && strings.Contains(tx.S, "too ") {
			topWord = tx.S
		}
	}
	if !strings.Contains(leftWord, "RIGHT") || !strings.Contains(topWord, "LOW") {
		t.Errorf("direction words: left %q, top %q", leftWord, topWord)
	}
}

// Nothing is drawn outside the 5 mm frame, and no two labels overlap.
func TestCalibrationFitsPage(t *testing.T) {
	for _, s := range testSheets {
		c := NewCalibrationPage(s.w, s.h, CalibrationInfo{Printer: "Brother_HL_L2395DW_series", Paper: "US Letter (8.5 × 11 in), portrait", OffsetX: 1.5 * mm, OffsetY: -0.8 * mm})
		in := func(x, y float64) bool {
			return x >= frameInset-0.01 && y >= frameInset-0.01 && x <= s.w-frameInset+0.01 && y <= s.h-frameInset+0.01
		}
		for _, l := range c.lines {
			if !in(l.X1, l.Y1) || !in(l.X2, l.Y2) {
				t.Errorf("%s: line %+v outside the frame", s.name, l)
			}
		}
		steps := false
		for i, a := range c.texts {
			x, y, w, h := a.box()
			if !in(x, y) || !in(x+w, y+h) {
				t.Errorf("%s: text %q outside the frame", s.name, a.S)
			}
			steps = steps || strings.HasPrefix(a.S, "2. Fold method")
			for _, b := range c.texts[i+1:] {
				bx, by, bw, bh := b.box()
				if x < bx+bw && bx < x+w && y < by+bh && by < y+h {
					t.Errorf("%s: %q overlaps %q", s.name, a.S, b.S)
				}
			}
		}
		// The full instructions fit from A5 up; smaller paper gets a pointer to the app.
		if !steps && s.w >= 148*mm-0.01 {
			t.Errorf("%s: instructions were dropped", s.name)
		}
	}
}

func TestFormats(t *testing.T) {
	for pt, want := range map[float64]string{in: "1 in", in / 2: "½ in", 4 * in: "4 in", 1.25 * in: "1¼ in"} {
		if got := fmtIn(pt); got != want {
			t.Errorf("fmtIn(%v) = %q, want %q", pt, got, want)
		}
	}
	if got := fmtMM(in); got != "25.4 mm" {
		t.Errorf("fmtMM = %q", got)
	}
	if got := fmtMM(100 * mm); got != "100 mm" {
		t.Errorf("fmtMM = %q", got)
	}
	if got := fmtOffset(1.5 * mm); got != "+1.5 mm (+0.059 in)" {
		t.Errorf("fmtOffset = %q", got)
	}
	if got := fmtOffset(0); got != "0" {
		t.Errorf("fmtOffset = %q", got)
	}
}

// Renders the PDF with PDFium and finds the crosses where they should be,
// shifted by the alignment offset.
func TestCalibrationPDFRendersShifted(t *testing.T) {
	if testing.Short() {
		t.Skip("starts the PDFium runtime")
	}
	const w, h, dpi = 8.5 * in, 11 * in, 150.0
	ox, oy := 3*mm, -2*mm
	var buf bytes.Buffer
	if err := WriteCalibrationPDF(&buf, w, h, CalibrationInfo{Printer: "Test", Paper: "US Letter", OffsetX: ox, OffsetY: oy}); err != nil {
		t.Fatal(err)
	}
	dir := os.Getenv("SHEETSMITH_CALIBRATION_OUT") // set to keep the PDF for inspection
	if dir == "" {
		dir = t.TempDir()
	}
	p := filepath.Join(dir, "calibration-letter.pdf")
	if err := os.WriteFile(p, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	img, err := formats.Load(context.Background(), p, formats.Options{DPI: dpi})
	if err != nil {
		t.Fatal(err)
	}
	n := img.(*image.NRGBA)
	px := func(pt float64) int { return int(math.Round(pt * dpi / 72)) }
	dark := func(x, y int) bool {
		i := y*n.Stride + x*4
		return n.Pix[i+3] > 128 && n.Pix[i] < 128
	}
	// Scan across each cross's horizontal arm 3 mm from its center: the
	// vertical arm should be the only dark run, at the shifted x.
	c := NewCalibrationPage(w, h, CalibrationInfo{})
	for _, p := range append(c.Crosses[:], c.Center) {
		y := px(p[1] + oy + 5*mm)
		var hits []int
		for x := px(p[0] + ox - 6*mm); x <= px(p[0]+ox+1*mm); x++ {
			if dark(x, y) {
				hits = append(hits, x)
			}
		}
		if len(hits) == 0 {
			t.Errorf("cross at %v: nothing dark on row %d", p, y)
			continue
		}
		mid := float64(hits[0]+hits[len(hits)-1]) / 2
		if want := (p[0] + ox) * dpi / 72; math.Abs(mid-want) > 1.5 {
			t.Errorf("cross at %v: vertical arm at x=%v px, want %v (hits %v)", p, mid, want, hits)
		}
	}
	if os.Getenv("SHEETSMITH_CALIBRATION_OUT") != "" {
		for _, s := range testSheets {
			f, _ := os.Create(filepath.Join(dir, "calibration-"+s.name+".pdf"))
			WriteCalibrationPDF(f, s.w, s.h, CalibrationInfo{Printer: "Brother_HL_L2395DW_series", Paper: s.name})
			f.Close()
		}
	}
	if !bytes.Contains(buf.Bytes(), []byte("/BaseFont /Helvetica")) {
		t.Error("no text font")
	}
}
