package export

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"io"
	"strings"
	"testing"

	"sheetsmith/internal/layout"
	"sheetsmith/internal/params"
)

type pngPages struct{ bufs map[int]*bytes.Buffer }

type nopWC struct{ io.Writer }

func (nopWC) Close() error { return nil }

func (o *pngPages) open(page int) (io.WriteCloser, error) {
	if o.bufs == nil {
		o.bufs = map[int]*bytes.Buffer{}
	}
	o.bufs[page] = &bytes.Buffer{}
	return nopWC{o.bufs[page]}, nil
}

// solidItem renders a sticker as one color over its cut rect plus bleed,
// with an optional transparent square hole in the middle.
func solidItem(name string, c layout.Cell, col color.NRGBA, hole bool) Item {
	return Item{Name: name, Cell: c, Render: func(_ context.Context, s float64) (*image.NRGBA, error) {
		r := c.Rect.Grow(c.Bleed)
		img := image.NewNRGBA(image.Rect(0, 0, int(r.W*s+0.5), int(r.H*s+0.5)))
		w, h := img.Rect.Dx(), img.Rect.Dy()
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				if hole && x > w*2/5 && x < w*3/5 && y > h*2/5 && y < h*3/5 {
					continue
				}
				img.SetNRGBA(x, y, col)
			}
		}
		return img, nil
	}}
}

func cell(i int, x, y, w, h float64, shape layout.Shape) layout.Cell {
	return layout.Cell{Index: i, Rect: layout.Rect{X: x, Y: y, W: w, H: h}, Shape: shape}
}

func runCricut(t *testing.T, pw, ph float64, items []Item, v params.Values) (img image.Image, warns, notes []string) {
	t.Helper()
	ex, ok := Get(CricutExporterID)
	if !ok {
		t.Fatal("no cricut exporter")
	}
	pg := Page{Items: items}
	for _, it := range items {
		pg.Cells = append(pg.Cells, it.Cell)
	}
	job := Job{PageW: pw, PageH: ph, Pages: []Page{pg},
		Warn: func(m string) { warns = append(warns, m) }, Note: func(m string) { notes = append(notes, m) }}
	out := &pngPages{}
	if err := ex.Export(context.Background(), job, params.Normalize(Specs(ex), v), out.open); err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(out.bufs[0])
	if err != nil {
		t.Fatal(err)
	}
	return img, warns, notes
}

func TestCricutExportHasNoMarksAndOthersLostTheOption(t *testing.T) {
	ex, _ := Get(CricutExporterID)
	for _, s := range Specs(ex) {
		if s.Key == "marks" || s.Key == "offsetX" {
			t.Errorf("cricut exporter has %s", s.Key)
		}
	}
	for _, id := range []string{"png", "jpeg", "svg", "pdf", "dxf"} {
		e, _ := Get(id)
		for _, s := range Specs(e) {
			if s.Key == "cricutArea" {
				t.Errorf("%s still has cricutArea", id)
			}
			for _, o := range s.Options {
				if s.Key == "marks" && o.Value == "cricut" {
					t.Errorf("%s still offers Cricut marks", id)
				}
			}
		}
	}
}

func TestCricutExportMasksStickersToTheirCutLines(t *testing.T) {
	red := color.NRGBA{200, 0, 0, 255}
	blue := color.NRGBA{0, 0, 200, 255}
	a := cell(0, 72, 72, 144, 144, layout.ShapeRect)
	a.Bleed = 9 // left out: Design Space adds its own
	b := cell(1, 288, 72, 144, 144, layout.ShapeEllipse)
	// A die-cut sticker: its own cut line (a triangle) instead of its cell.
	c := cell(2, 72, 288, 144, 144, layout.ShapeRect)
	tri := solidItem("Tri", c, red, false)
	tri.CutPath = func(context.Context) (Path, error) {
		return PolyPath([][][2]float64{{{72, 432}, {144, 288}, {216, 432}}}), nil
	}
	img, warns, notes := runCricut(t, 612, 792, []Item{solidItem("A", a, red, true), solidItem("B", b, blue, false), tri}, params.Values{"dpi": "150"})
	if len(warns) != 0 {
		t.Fatalf("warnings: %v", warns)
	}
	// Cropped to the cut lines: x 72..432, y 72..432 pt = 5 × 5 in.
	if sz := img.Bounds().Size(); sz.X != 750 || sz.Y != 750 {
		t.Fatalf("size %v", sz)
	}
	all := strings.Join(notes, "\n")
	for _, want := range []string{"Print Then Cut image", "5 × 5 in", "Letter", "Add Bleed"} {
		if !strings.Contains(all, want) {
			t.Errorf("notes lack %q:\n%s", want, all)
		}
	}
	px := func(xPt, yPt float64) color.NRGBA {
		return color.NRGBAModel.Convert(img.At(int((xPt-72)*150/72), int((yPt-72)*150/72))).(color.NRGBA)
	}
	for _, tc := range []struct {
		name   string
		x, y   float64
		want   color.NRGBA
		opaque bool
	}{
		{"A near its edge", 75, 75, red, true},
		{"A's hole filled with paper", 144, 144, color.NRGBA{255, 255, 255, 255}, true},
		{"gap between A and B", 250, 144, color.NRGBA{}, false},
		{"B's corner (outside the ellipse)", 292, 76, color.NRGBA{}, false},
		{"B's center", 360, 144, blue, true},
		{"triangle's corner (outside its cut)", 76, 292, color.NRGBA{}, false},
		{"triangle's middle", 144, 400, red, true},
	} {
		got := px(tc.x, tc.y)
		if tc.opaque && got != tc.want || !tc.opaque && got.A != 0 {
			t.Errorf("%s: %v", tc.name, got)
		}
	}
}

func TestCricutExportWarnsAboutGapsAreaAndPaper(t *testing.T) {
	sq := func(i int, x, y, w float64, name string) Item {
		return solidItem(name, cell(i, x, y, w, w, layout.ShapeRect), color.NRGBA{0, 0, 0, 255}, false)
	}
	// 18 pt (1/4 in) apart: fine.
	if _, w, _ := runCricut(t, 612, 792, []Item{sq(0, 72, 72, 100, "a"), sq(1, 190, 72, 100, "b")}, nil); len(w) != 0 {
		t.Fatalf("spaced: %v", w)
	}
	// 2 pt apart and touching: one warning naming them.
	_, w, _ := runCricut(t, 612, 792, []Item{sq(0, 72, 72, 100, "Cat"), sq(1, 174, 72, 100, "Dog"), sq(2, 72, 172, 100, "")}, nil)
	if len(w) != 1 || !strings.Contains(w[0], `"Cat" and "Dog" are 0.7 mm apart`) || !strings.Contains(w[0], `"Cat" and the sticker in cell 3 touch`) {
		t.Fatalf("close: %v", w)
	}
	// A 7 × 9 in block fits the current Letter area but not the older one.
	block := []Item{sq(0, 54, 54, 252, "a"), sq(1, 324, 54, 234, "b"), sq(2, 54, 400, 300, "c")}
	if _, w, _ := runCricut(t, 612, 792, block, nil); len(w) != 0 {
		t.Fatalf("current: %v", w)
	}
	if _, w, _ := runCricut(t, 612, 792, block, params.Values{"cricutArea": CricutLegacyKey}); len(w) != 1 || !strings.Contains(w[0], "6.75 × 9.25 in") {
		t.Fatalf("legacy: %v", w)
	}
	// Paper Design Space doesn't offer: checked against Letter.
	_, w, notes := runCricut(t, 288, 432, []Item{sq(0, 20, 20, 100, "a")}, nil)
	if len(w) != 1 || !strings.Contains(w[0], "4 × 6 in") || !strings.Contains(strings.Join(notes, " "), "choose Letter paper") {
		t.Fatalf("4×6: %v %v", w, notes)
	}
}
