package editor

import (
	"context"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"sheetsmith/internal/adjust"
	"sheetsmith/internal/document"
	"sheetsmith/internal/params"
)

// A red star-ish blob on white, like a JPEG sticker before background removal.
func blobOnWhite(t *testing.T) string {
	img := image.NewNRGBA(image.Rect(0, 0, 300, 300))
	for y := 0; y < 300; y++ {
		for x := 0; x < 300; x++ {
			dx, dy := float64(x)-150, float64(y)-150
			r := 90 + 30*math.Sin(5*math.Atan2(dy, dx))
			c := []uint8{255, 255, 255, 255}
			if math.Hypot(dx, dy) < r {
				c = []uint8{230, 40, 60, 255}
			}
			copy(img.Pix[y*img.Stride+x*4:], c)
		}
	}
	p := filepath.Join(t.TempDir(), "blob.png")
	f, _ := os.Create(p)
	png.Encode(f, img)
	f.Close()
	return p
}

func TestDieCutExports(t *testing.T) {
	e := New(nil)
	res := e.Import([]string{blobOnWhite(t)}, -1)
	id := res.Added[0]
	rb, _ := adjust.NewInstance("remove-background")
	e.SetAdjustments(id, []adjust.Instance{rb}, Change{})
	e.SetTransform(id, params.Values{"dieCut": true, "dieCutWidth": 8.0, "fit": "contain"}, Change{})
	e.Duplicate(id, false)
	waitAll(t, e)

	// PDF with cut lines: the die-cut contour is a long polyline, not a rectangle.
	pdf := &memOutput{}
	if _, err := e.Export(context.Background(), "pdf", params.Values{"dpi": "150", "cutLines": "used", "encoding": "lossless"}, pdf.open, nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(pdf.pages[0].String(), "/ICCBased") {
		t.Error("PDF images should be tagged with the sRGB profile")
	}

	svg := &memOutput{}
	if _, err := e.Export(context.Background(), "svg", params.Values{"which": "all"}, svg.open, nil); err != nil {
		t.Fatal(err)
	}
	doc := svg.pages[0].String()
	paths := regexp.MustCompile(`<path d="([^"]+)"`).FindAllStringSubmatch(doc, -1)
	if len(paths) != 12 { // 2 die-cut contours + 10 empty cells
		t.Fatalf("SVG has %d cut paths, want 12", len(paths))
	}
	if n := strings.Count(paths[0][1], "L"); n < 20 {
		t.Errorf("die-cut contour has only %d segments; expected a traced outline", n)
	}
	if !strings.Contains(doc, `width="8.5in"`) {
		t.Error("SVG must carry physical size in inches")
	}

	dxf := &memOutput{}
	if _, err := e.Export(context.Background(), "dxf", params.Values{"units": "mm"}, dxf.open, nil); err != nil {
		t.Fatal(err)
	}
	d := dxf.pages[0].String()
	if strings.Count(d, "\nPOLYLINE\n") != 2 || !strings.HasSuffix(d, "EOF\n") {
		t.Fatalf("DXF: %d polylines", strings.Count(d, "\nPOLYLINE\n"))
	}

	// Switching the layout keeps working (die-cut in a hex honeycomb).
	e.SetLayout(document.LayoutConfig{Type: "honeycomb", Values: params.Values{"shape": "hexagon"}}, Change{})
	if _, err := e.Export(context.Background(), "svg", nil, (&memOutput{}).open, nil); err != nil {
		t.Fatal(err)
	}
}

// Cricut Print Then Cut: the die-cut sticker's PNG is transparent outside
// its traced outline (where the cell is still white artwork) and the export
// says what size to set in Design Space.
func TestDieCutCricutExport(t *testing.T) {
	e := New(nil)
	res := e.Import([]string{blobOnWhite(t)}, -1)
	id := res.Added[0]
	rb, _ := adjust.NewInstance("remove-background")
	e.SetAdjustments(id, []adjust.Instance{rb}, Change{})
	e.SetTransform(id, params.Values{"dieCut": true, "dieCutWidth": 8.0, "fit": "contain"}, Change{})
	waitAll(t, e)

	out := &memOutput{}
	rep, err := e.Export(context.Background(), "cricut", params.Values{"dpi": "150"}, out.open, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Notes) == 0 || !strings.Contains(strings.Join(rep.Notes, " "), "Print Then Cut image") {
		t.Fatalf("notes: %v", rep.Notes)
	}
	img, err := png.Decode(out.pages[0])
	if err != nil {
		t.Fatal(err)
	}
	b := img.Bounds()
	// Cropped to the die-cut outline: a star inside a square-ish image with
	// transparent corners and an opaque middle.
	if _, _, _, a := img.At(b.Min.X+1, b.Min.Y+1).RGBA(); a != 0 {
		t.Errorf("corner alpha %d, want transparent", a)
	}
	if _, _, _, a := img.At(b.Dx()/2, b.Dy()/2).RGBA(); a != 0xffff {
		t.Errorf("middle alpha %d, want opaque", a)
	}
	v := e.State()
	cell := v.Cells[v.Stickers[0].Cell].Rect
	if float64(b.Dx()) > cell.W*150/72+1 || float64(b.Dy()) > cell.H*150/72+1 {
		t.Errorf("image %v larger than the cell %v", b, cell)
	}
}
