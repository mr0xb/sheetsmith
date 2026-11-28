package formats

import (
	"context"
	"image"
	"os"
	"path/filepath"
	"testing"

	"sheetsmith/internal/export/pdfdoc"
)

// Round-trips a vector PDF through PDFium (WebAssembly). Also covers .ai,
// which uses the same decoder.
func TestPDFDecode(t *testing.T) {
	if testing.Short() {
		t.Skip("starts the PDFium runtime")
	}
	doc := pdfdoc.New()
	page := doc.AddPage(144, 72) // 2 × 1 in
	page.FillRect(0, 0, 72, 72, 255, 0, 0)
	// An anti-aliased red ring on the right half gives partially transparent pixels.
	page.BeginPath().MoveTo(128, 36).CurveTo(128, 45, 117, 52, 108, 52).CurveTo(99, 52, 88, 45, 88, 36).Stroke(3, 255, 0, 0, nil)
	page.Finish()
	p := filepath.Join(t.TempDir(), "art.ai")
	f, _ := os.Create(p)
	doc.WriteTo(f)
	f.Close()

	img, err := Load(context.Background(), p, Options{DPI: 72})
	if err != nil {
		t.Fatal(err)
	}
	b := img.Bounds()
	if b.Dx() != 144 || b.Dy() != 72 {
		t.Fatalf("size %v", b)
	}
	n := img.(*image.NRGBA)
	if r, a := n.Pix[(36*n.Stride)+36*4], n.Pix[(36*n.Stride)+36*4+3]; r < 250 || a != 255 {
		t.Fatalf("left half should be opaque red, got r=%d a=%d", r, a)
	}
	partial := 0
	for i := 0; i < len(n.Pix); i += 4 {
		if a := n.Pix[i+3]; a > 20 && a < 235 {
			partial++
			if n.Pix[i] < 245 { // premultiplied data would darken the red
				t.Fatalf("partially transparent pixel should stay pure red, got r=%d a=%d", n.Pix[i], a)
			}
		}
	}
	if partial == 0 {
		t.Fatal("expected anti-aliased pixels")
	}
	if a := n.Pix[(36*n.Stride)+108*4+3]; a != 0 {
		t.Fatalf("right half should be transparent, got a=%d", a)
	}
}
