package formats

import (
	"image"
	"testing"

	"sheetsmith/internal/imgutil"
)

func TestOrientRotates(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 3, 2))
	img.Pix[0] = 255              // top-left red
	out := imgutil.Orient(img, 6) // 90° clockwise
	if out.Rect.Dx() != 2 || out.Rect.Dy() != 3 {
		t.Fatalf("size %v", out.Rect)
	}
	// After clockwise rotation, the old top-left is at top-right.
	if out.Pix[(0*out.Stride)+1*4] != 255 {
		t.Fatal("pixel not at top-right")
	}
}
