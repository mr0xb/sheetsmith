package export

import (
	"math"
	"strings"
	"testing"

	"sheetsmith/internal/layout"
	"sheetsmith/internal/params"
)

func near(a, b float64) bool { return math.Abs(a-b) < 1e-6 }

func TestCricutArea(t *testing.T) {
	for _, tc := range []struct {
		name        string
		pw, ph      float64
		legacy      bool
		want        string
		maxW, maxH  float64 // inches
		unsupported bool
	}{
		{"letter", 612, 792, false, "Letter", 7.44, 9.94, false},
		{"letter landscape", 792, 612, false, "Letter", 9.94, 7.44, false},
		{"a4", 210 * mm, 297 * mm, false, "A4", 7.2, 10.62, false},
		{"legal", 612, 1008, false, "Legal", 7.44, 12.94, false},
		{"tabloid", 792, 1224, false, "Tabloid", 9.94, 15.94, false},
		{"a3 landscape", 420 * mm, 297 * mm, false, "A3", 15.44, 10.64, false},
		{"custom ≈ letter", 612.5, 791.8, false, "Letter", 7.44, 9.94, false},
		{"legacy letter", 612, 792, true, "Letter", 6.75, 9.25, false},
		{"legacy a4 landscape", 297 * mm, 210 * mm, true, "A4", 9.25, 6.75, false},
		{"legacy tabloid", 792, 1224, true, "", 0, 0, true},
		{"a5", 148 * mm, 210 * mm, false, "", 0, 0, true},
		{"photo 4x6", 288, 432, false, "", 0, 0, true},
	} {
		p, ok := CricutArea(tc.pw, tc.ph, tc.legacy)
		if ok == tc.unsupported {
			t.Errorf("%s: ok = %v", tc.name, ok)
			continue
		}
		if !ok {
			continue
		}
		if p.Name != tc.want || !near(p.MaxW, tc.maxW*72) || !near(p.MaxH, tc.maxH*72) {
			t.Errorf("%s: got %s %.2f × %.2f in", tc.name, p.Name, p.MaxW/72, p.MaxH/72)
		}
		if p.MaxW >= p.PaperW || p.MaxH >= p.PaperH {
			t.Errorf("%s: area %v × %v larger than the paper", tc.name, p.MaxW, p.MaxH)
		}
	}
}

func TestCricutAreasLeaveMarginsForMarks(t *testing.T) {
	// Every current area is the paper less ~0.5 in per side (room for the marks).
	for _, p := range cricutPapers {
		mx, my := (p.PaperW-p.MaxW)/2/72, (p.PaperH-p.MaxH)/2/72
		if mx < 0.5 || mx > 0.56 || my < 0.5 || my > 0.56 {
			t.Errorf("%s: margins %.3f × %.3f in", p.Name, mx, my)
		}
	}
}

func TestCricutFit(t *testing.T) {
	const w, h = 7.44 * 72, 9.94 * 72
	r := func(x, y, w, h float64) layout.Rect { return layout.Rect{X: x, Y: y, W: w, H: h} }

	// Nothing on the page fits, and the area is reported at the origin.
	if _, a, fits := CricutFit(nil, w, h); !fits || a.W != w || a.H != h {
		t.Fatal("empty page should fit")
	}
	// Two stickers spanning exactly the area (within rounding) fit, and the
	// area is centered on their bounding box.
	c, a, fits := CricutFit([]layout.Rect{r(40, 50, 100, 100), r(40+w-100.3, 50+h-100, 100.3, 100)}, w, h)
	if !fits {
		t.Fatalf("exact span should fit: %+v", c)
	}
	if !near(c.W, w) || !near(a.X, 40) || !near(a.Y, 50) {
		t.Fatalf("content %+v area %+v", c, a)
	}
	// One point too wide doesn't.
	if _, _, fits := CricutFit([]layout.Rect{r(0, 0, w+1, 10)}, w, h); fits {
		t.Fatal("too wide should not fit")
	}
	if _, _, fits := CricutFit([]layout.Rect{r(0, 0, 10, 10), r(0, h, 10, 10)}, w, h); fits {
		t.Fatal("too tall should not fit")
	}
	// The position on the page doesn't matter, only the span.
	c, a, fits = CricutFit([]layout.Rect{r(500, 600, 50, 80)}, w, h)
	if !fits || !near(a.X+a.W/2, 525) || !near(a.Y+a.H/2, 640) {
		t.Fatalf("content %+v area %+v", c, a)
	}
}

func TestCricutWarning(t *testing.T) {
	ex, _ := Get("png")
	run := func(pw, ph float64, cells []layout.Cell, extra params.Values) []string {
		var warns []string
		pg := Page{Cells: cells}
		for _, c := range cells {
			pg.Items = append(pg.Items, Item{Cell: c})
		}
		job := Job{PageW: pw, PageH: ph, Pages: []Page{pg}, Warn: func(m string) { warns = append(warns, m) }}
		v := params.Values{"marks": "cricut"}
		for k, x := range extra {
			v[k] = x
		}
		if marks := Marks(job, pg, params.Normalize(Specs(ex), v)); len(marks) != 0 {
			t.Fatal("Cricut draws no marks")
		}
		return warns
	}
	cell := func(x, y, w, h, bleed float64) layout.Cell {
		return layout.Cell{Rect: layout.Rect{X: x, Y: y, W: w, H: h}, Bleed: bleed}
	}
	// A 7 × 9 in block on Letter fits the current area...
	inside := []layout.Cell{cell(54, 54, 252, 324, 0), cell(306, 54, 252, 324, 0), cell(54, 378, 504, 324, 0)}
	if w := run(612, 792, inside, nil); len(w) != 0 {
		t.Fatalf("unexpected warning %v", w)
	}
	// ...but not the older 6.75 × 9.25 in one.
	if w := run(612, 792, inside, params.Values{"cricutArea": "legacy"}); len(w) != 1 || !strings.Contains(w[0], "6.75 × 9.25 in") {
		t.Fatalf("legacy: %v", w)
	}
	// Bleed counts: 7.4 in of cut lines plus 0.1 in of bleed on each side is too wide.
	bled := []layout.Cell{cell(39.6, 54, 532.8, 300, 7.2)}
	if w := run(612, 792, bled, nil); len(w) != 1 || !strings.Contains(w[0], "7.6 × 4.37 in") || !strings.Contains(w[0], "7.44 × 9.94 in") {
		t.Fatalf("bleed: %v", w)
	}
	// Unsupported paper is reported.
	if w := run(288, 432, []layout.Cell{cell(10, 10, 50, 50, 0)}, nil); len(w) != 1 || !strings.Contains(w[0], "4 × 6 in") {
		t.Fatalf("4×6: %v", w)
	}
}

func TestCricutOptionOnlyForDesignSpaceFormats(t *testing.T) {
	for id, want := range map[string]bool{"png": true, "jpeg": true, "svg": true, "pdf": false, "dxf": false} {
		ex, ok := Get(id)
		if !ok {
			t.Fatalf("no exporter %s", id)
		}
		has := false
		for _, s := range Specs(ex) {
			if s.Key == "marks" {
				for _, o := range s.Options {
					has = has || o.Value == "cricut"
				}
			}
		}
		if has != want {
			t.Errorf("%s: Cricut option = %v", id, has)
		}
	}
}

func TestCricutGuideArea(t *testing.T) {
	const pw, ph, w, h = 612.0, 792.0, 7.44 * 72, 9.94 * 72
	// Empty page: centered on the paper.
	a, fits := CricutGuideArea(pw, ph, nil, w, h)
	if !fits || !near(a.X, (pw-w)/2) || !near(a.Y, (ph-h)/2) {
		t.Fatalf("empty: %+v", a)
	}
	// Stickers in the top-left corner: the area is pushed back onto the
	// paper and still covers them.
	st := []layout.Rect{{X: 10, Y: 10, W: 200, H: 200}}
	a, fits = CricutGuideArea(pw, ph, st, w, h)
	if !fits || a.X != 0 || a.Y != 0 {
		t.Fatalf("corner: %+v", a)
	}
	// Stickers at the bottom-right edge.
	st = []layout.Rect{{X: 400, Y: 600, W: 212, H: 192}}
	a, _ = CricutGuideArea(pw, ph, st, w, h)
	if !near(a.X+a.W, pw) || !near(a.Y+a.H, ph) {
		t.Fatalf("bottom-right: %+v", a)
	}
}
