package render

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"sheetsmith/internal/layout"
	"sheetsmith/internal/params"
)

// dump writes img to $SHEETSMITH_TEST_OUT/name.png when set, for looking at.
func dump(t *testing.T, name string, img image.Image) {
	dir := os.Getenv("SHEETSMITH_TEST_OUT")
	if dir == "" {
		return
	}
	f, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	png.Encode(f, img)
}

func textReq(s string, w, h float64, style params.Values) Request {
	txt := NewText(s)
	for k, v := range style {
		txt.Style[k] = v
	}
	return Request{
		Cell:    layout.Cell{Rect: layout.Rect{W: w, H: h}, Shape: layout.ShapeRect},
		PxPerPt: 4, Text: txt, Quality: Print,
	}
}

// inkBox returns the bounding box of pixels with alpha above half.
func inkBox(img *image.NRGBA) image.Rectangle {
	var r image.Rectangle
	first := true
	for y := 0; y < img.Rect.Dy(); y++ {
		for x := 0; x < img.Rect.Dx(); x++ {
			if img.Pix[y*img.Stride+x*4+3] < 128 {
				continue
			}
			p := image.Rect(x, y, x+1, y+1)
			if first {
				r, first = p, false
			} else {
				r = r.Union(p)
			}
		}
	}
	return r
}

func TestTextRendersInk(t *testing.T) {
	img := RenderCell(textReq("Hello", 144, 72, params.Values{"sizing": SizeFixed, "size": 24.0, "color": "#ff0000"}))
	dump(t, "text-hello", img)
	if img.Rect.Dx() != 576 || img.Rect.Dy() != 288 {
		t.Fatalf("size %v", img.Rect)
	}
	box := inkBox(img)
	if box.Empty() {
		t.Fatal("no text drawn")
	}
	// Centered both ways by default.
	cx, cy := (box.Min.X+box.Max.X)/2, (box.Min.Y+box.Max.Y)/2
	if abs(cx-288) > 12 || abs(cy-144) > 16 {
		t.Errorf("ink box %v not centered", box)
	}
	// 24 pt text at 4 px/pt: cap height of Go is ~0.72 em, ~70 px.
	if box.Dy() < 55 || box.Dy() > 100 {
		t.Errorf("ink height %d px, want ~70 for 24pt", box.Dy())
	}
	// Ink is the text color; the rest stays transparent.
	if p := at(img, 2, 2); p[3] != 0 {
		t.Errorf("corner %v, want transparent", p)
	}
	found := false
	for y := box.Min.Y; y < box.Max.Y && !found; y++ {
		for x := box.Min.X; x < box.Max.X; x++ {
			if p := at(img, x, y); p == [4]uint8{255, 0, 0, 255} {
				found = true
				break
			}
		}
	}
	if !found {
		t.Error("no solid red pixel in the text")
	}
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func TestTextAlignment(t *testing.T) {
	base := params.Values{"sizing": SizeFixed, "size": 14.0, "padding": 6.0}
	box := func(align, valign string) image.Rectangle {
		s := params.Values{"align": align, "valign": valign}
		for k, v := range base {
			s[k] = v
		}
		return inkBox(RenderCell(textReq("Align", 200, 100, s)))
	}
	pad := 6 * 4
	if b := box("left", "top"); b.Min.X < pad-2 || b.Min.X > pad+8 || b.Min.Y > pad+20 {
		t.Errorf("left/top ink %v", b)
	}
	if b := box("right", "bottom"); 800-b.Max.X < pad-2 || 800-b.Max.X > pad+8 || 400-b.Max.Y > pad+30 {
		t.Errorf("right/bottom ink %v", b)
	}
	l, c, r := box("left", "middle"), box("center", "middle"), box("right", "middle")
	if !(l.Min.X < c.Min.X && c.Min.X < r.Min.X) || abs(l.Dx()-c.Dx()) > 2 {
		t.Errorf("left %v center %v right %v", l, c, r)
	}
}

func TestTextShrinkAndFill(t *testing.T) {
	long := strings.Repeat("Extraordinarily ", 12)
	fixed := inkBox(RenderCell(textReq(long, 144, 72, params.Values{"sizing": SizeFixed, "size": 24.0, "wrap": false})))
	shrunk := inkBox(RenderCell(textReq(long, 144, 72, params.Values{"sizing": SizeShrink, "size": 24.0, "wrap": false})))
	if fixed.Dx() < 570 { // overflows the 576 px cell
		t.Errorf("fixed-size long text should overflow, ink %v", fixed)
	}
	if shrunk.Dy() >= fixed.Dy()/2 {
		t.Errorf("shrink didn't shrink: %v vs fixed %v", shrunk, fixed)
	}
	pad := 4 * 4
	if shrunk.Min.X < pad-2 || shrunk.Max.X > 576-pad+2 {
		t.Errorf("shrunk text %v outside the padding", shrunk)
	}
	// Short text keeps its size in shrink mode, and grows in fill mode.
	short := inkBox(RenderCell(textReq("Hi", 144, 72, params.Values{"sizing": SizeShrink, "size": 12.0})))
	filled := inkBox(RenderCell(textReq("Hi", 144, 72, params.Values{"sizing": SizeFill, "size": 12.0})))
	if filled.Dy() < 2*short.Dy() {
		t.Errorf("fill %v should be much bigger than 12pt %v", filled, short)
	}
	if filled.Min.Y < pad-2 || filled.Max.Y > 288-pad+2 {
		t.Errorf("filled text %v outside the cell padding", filled)
	}

	// With wrapping, long text breaks into several lines instead.
	wrapped := RenderCell(textReq(long, 144, 72, params.Values{"sizing": SizeShrink, "size": 24.0}))
	dump(t, "text-wrapped", wrapped)
	if w := inkBox(wrapped); w.Dy() <= shrunk.Dy()*2 {
		t.Errorf("wrapped text should take several lines: %v vs one line %v", w, shrunk)
	}
}

func TestTextLayoutIsResolutionIndependent(t *testing.T) {
	// Preview and export pick the same size and line breaks, so the ink
	// covers the same share of the cell at any resolution.
	s := "The quick brown fox jumps over the lazy dog"
	at := func(px float64) image.Rectangle {
		r := textReq(s, 144, 72, params.Values{"sizing": SizeFill})
		r.PxPerPt = px
		return inkBox(RenderCell(r))
	}
	lo, hi := at(1), at(8.33)
	if d := float64(hi.Dx())/8.33 - float64(lo.Dx()); d > 2 || d < -2 {
		t.Errorf("width differs between resolutions: %v at 1px/pt, %v at 8.33px/pt", lo, hi)
	}
}

func TestTextOutlineAndStyles(t *testing.T) {
	plain := RenderCell(textReq("O", 72, 72, params.Values{"sizing": SizeFixed, "size": 36.0}))
	outlined := RenderCell(textReq("O", 72, 72, params.Values{"sizing": SizeFixed, "size": 36.0, "outline": true, "outlineColor": "#00ff00", "outlineWidth": 3.0}))
	dump(t, "text-outline", outlined)
	pb, ob := inkBox(plain), inkBox(outlined)
	// 3 pt at 4 px/pt grows each side by about 12 px.
	if g := pb.Min.X - ob.Min.X; g < 9 || g > 15 {
		t.Errorf("outline grew the left edge by %d px, want ~12 (%v vs %v)", g, ob, pb)
	}
	// Just outside the glyph: outline color.
	if p := at(outlined, pb.Min.X-6, (pb.Min.Y+pb.Max.Y)/2); p[1] != 255 || p[0] != 0 {
		t.Errorf("outline pixel %v, want green", p)
	}
	bold := inkBox(RenderCell(textReq("Wide", 200, 72, params.Values{"sizing": SizeFixed, "size": 24.0, "bold": true})))
	regular := inkBox(RenderCell(textReq("Wide", 200, 72, params.Values{"sizing": SizeFixed, "size": 24.0})))
	if bold.Dx() <= regular.Dx() {
		t.Errorf("bold %v should be wider than regular %v", bold, regular)
	}
}

func TestTextRotatedQuarterTurn(t *testing.T) {
	// A tall cell rotated 90°: the text runs along the long side.
	r := textReq("Sideways text", 72, 288, params.Values{"sizing": SizeFill})
	r.Transform = params.Values{"rotation": 90.0}
	img := RenderCell(r)
	dump(t, "text-rotated", img)
	b := inkBox(img)
	if b.Dy() < 3*b.Dx() {
		t.Errorf("rotated text ink %v should be tall and narrow", b)
	}
}

func TestTextOverImageAndMissingFont(t *testing.T) {
	r := textReq("X", 50, 50, params.Values{"sizing": SizeFill, "color": "#0000ff"})
	r.Source = solidRGBA(10, 10, 255, 255, 0)
	r.Text.Font = "No Such Font Family"
	img := RenderCell(r)
	if p := at(img, 1, 1); p != [4]uint8{255, 255, 0, 255} {
		t.Errorf("image under text = %v", p)
	}
	if inkBox(img).Empty() {
		t.Fatal("nothing drawn")
	}
	blue := 0
	for i := 0; i < len(img.Pix); i += 4 {
		if img.Pix[i+2] > 200 && img.Pix[i] < 50 {
			blue++
		}
	}
	if blue == 0 {
		t.Error("missing font should fall back to the default, but no text was drawn")
	}
	// A typed nil source (as the editor passes for text stickers) is no image.
	r.Source = (*image.NRGBA)(nil)
	if p := at(RenderCell(r), 1, 1); p[3] != 0 {
		t.Errorf("nil source drew %v", p)
	}
}

func TestTextDieCutContour(t *testing.T) {
	r := textReq("Hi", 144, 72, params.Values{"sizing": SizeFill})
	r.Transform = params.Values{"dieCut": true, "dieCutWidth": 4.0}
	r.PxPerPt = 2
	loops, ok := CutContour(r)
	if !ok || len(loops) == 0 {
		t.Fatalf("no die-cut contour around text: ok=%v loops=%d", ok, len(loops))
	}
}

func TestTextName(t *testing.T) {
	for in, want := range map[string]string{
		"":                        "Text",
		"\n  Jane   Doe \n123 St": "Jane Doe",
		strings.Repeat("a", 50):   strings.Repeat("a", 39) + "…",
	} {
		if got := TextName(in); got != want {
			t.Errorf("TextName(%q) = %q, want %q", in, got, want)
		}
	}
}
