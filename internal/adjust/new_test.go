package adjust

import (
	"image"
	"math"
	"os"
	"path/filepath"
	"testing"

	"sheetsmith/internal/params"
)

func apply(t *testing.T, id string, img *image.NRGBA, v params.Values) {
	t.Helper()
	a, ok := Get(id)
	if !ok {
		t.Fatalf("adjustment %s not registered", id)
	}
	a.Apply(img, params.Normalize(a.Info().Params, v), Context{PxPerPt: 2})
}

// A white background with a red square that has a white "eye" inside.
func stickerOnWhite() *image.NRGBA {
	img := sizedSolid(40, 40, 255, 255, 255)
	for y := 10; y < 30; y++ {
		for x := 10; x < 30; x++ {
			i := y*img.Stride + x*4
			img.Pix[i], img.Pix[i+1], img.Pix[i+2] = 220, 30, 30
			if x >= 18 && x < 22 && y >= 18 && y < 22 {
				img.Pix[i], img.Pix[i+1], img.Pix[i+2] = 255, 255, 255
			}
		}
	}
	return img
}

func alphaAt(img *image.NRGBA, x, y int) uint8 { return img.Pix[y*img.Stride+x*4+3] }

func TestRemoveBackground(t *testing.T) {
	img := stickerOnWhite()
	apply(t, "remove-background", img, nil) // auto color, connected to edges
	if a := alphaAt(img, 2, 2); a != 0 {
		t.Errorf("background alpha = %d, want 0", a)
	}
	if a := alphaAt(img, 15, 15); a != 255 {
		t.Errorf("artwork alpha = %d, want 255", a)
	}
	if a := alphaAt(img, 20, 20); a != 255 {
		t.Errorf("enclosed white 'eye' was removed (alpha %d); edges mode must keep it", a)
	}

	img = stickerOnWhite()
	apply(t, "remove-background", img, params.Values{"mode": "everywhere"})
	if a := alphaAt(img, 20, 20); a != 0 {
		t.Errorf("everywhere mode should remove the enclosed white too, alpha %d", a)
	}
}

func TestCurvesIdentityAndInvert(t *testing.T) {
	img := sizedSolid(4, 4, 100, 150, 200)
	apply(t, "curves", img, nil)
	if img.Pix[0] != 100 || img.Pix[1] != 150 || img.Pix[2] != 200 {
		t.Fatalf("default curve changed pixels: %v", img.Pix[:3])
	}
	// JSON-shaped points (as sent by the UI): an inverting red curve.
	apply(t, "curves", img, params.Values{"r": []any{[]any{0.0, 1.0}, []any{1.0, 0.0}}})
	if img.Pix[0] != 155 || img.Pix[1] != 150 {
		t.Fatalf("red curve: got %v", img.Pix[:3])
	}
	// Monotone: a curve through the midpoint never overshoots.
	c := monotoneCurve([][2]float64{{0, 0}, {0.5, 0.9}, {0.6, 0.95}, {1, 1}})
	for x := 0.0; x <= 1; x += 0.01 {
		if y := c(x); y < 0 || y > 1.0001 {
			t.Fatalf("overshoot at %v: %v", x, y)
		}
	}
}

func TestAutoLevelsStretches(t *testing.T) {
	img := sizedSolid(10, 10, 100, 100, 100)
	for i := 0; i < 50*4; i += 4 { // half the pixels at 150
		img.Pix[i], img.Pix[i+1], img.Pix[i+2] = 150, 150, 150
	}
	apply(t, "auto-levels", img, params.Values{"clip": 0.0})
	if img.Pix[0] != 255 || img.Pix[len(img.Pix)-4] != 0 {
		t.Fatalf("expected full range, got %d..%d", img.Pix[len(img.Pix)-4], img.Pix[0])
	}
}

func TestAutoWhiteBalanceNeutralizes(t *testing.T) {
	img := sizedSolid(8, 8, 200, 160, 120) // warm cast
	apply(t, "auto-white-balance", img, nil)
	r, b := int(img.Pix[0]), int(img.Pix[2])
	if d := r - b; d > 6 || d < -6 {
		t.Fatalf("cast not removed: r=%d b=%d", r, b)
	}
}

func TestChannelMixerSwap(t *testing.T) {
	img := sizedSolid(2, 2, 200, 50, 10)
	apply(t, "channel-mixer", img, params.Values{"rr": 0.0, "rb": 100.0, "bb": 0.0, "br": 100.0})
	if img.Pix[0] != 10 || img.Pix[2] != 200 {
		t.Fatalf("swap failed: %v", img.Pix[:3])
	}
}

func TestThresholdStencil(t *testing.T) {
	img := stickerOnWhite()
	apply(t, "threshold", img, params.Values{"stencil": true, "smooth": 0.0})
	if alphaAt(img, 2, 2) != 0 || alphaAt(img, 15, 15) != 255 {
		t.Fatalf("stencil: bg alpha %d, art alpha %d", alphaAt(img, 2, 2), alphaAt(img, 15, 15))
	}
}

func TestLUT(t *testing.T) {
	// 2×2×2 LUT that inverts colors.
	cube := "TITLE \"invert\"\nLUT_3D_SIZE 2\n"
	for b := 0; b < 2; b++ {
		for g := 0; g < 2; g++ {
			for r := 0; r < 2; r++ {
				cube += string(rune('0'+1-r)) + " " + string(rune('0'+1-g)) + " " + string(rune('0'+1-b)) + "\n"
			}
		}
	}
	p := filepath.Join(t.TempDir(), "invert.cube")
	os.WriteFile(p, []byte(cube), 0o644)
	img := sizedSolid(2, 2, 255, 0, 64)
	apply(t, "lut", img, params.Values{"file": p})
	if img.Pix[0] != 0 || img.Pix[1] != 255 || math.Abs(float64(img.Pix[2])-191) > 1 {
		t.Fatalf("LUT invert: %v", img.Pix[:3])
	}
	// Missing file is a harmless no-op.
	img = sizedSolid(2, 2, 10, 20, 30)
	apply(t, "lut", img, params.Values{"file": "/nonexistent.cube"})
	if img.Pix[0] != 10 {
		t.Fatal("missing LUT changed the image")
	}
}

func TestGrainDeterministic(t *testing.T) {
	a, b := sizedSolid(30, 30, 128, 128, 128), sizedSolid(30, 30, 128, 128, 128)
	apply(t, "grain", a, nil)
	apply(t, "grain", b, nil)
	for i := range a.Pix {
		if a.Pix[i] != b.Pix[i] {
			t.Fatal("grain must be identical for the same seed (preview == print)")
		}
	}
}

func sizedSolid(w, h int, r, g, b uint8) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = r, g, b, 255
	}
	return img
}

// Background detection must work when the image doesn't reach the cell
// border (inset for a die-cut outline, "fit inside", rotation).
func TestRemoveBackgroundInset(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 60, 60))
	src := stickerOnWhite()
	for y := 0; y < 40; y++ {
		copy(img.Pix[(y+10)*img.Stride+10*4:], src.Pix[y*src.Stride:y*src.Stride+40*4])
	}
	apply(t, "remove-background", img, nil)
	if a := alphaAt(img, 12, 12); a != 0 {
		t.Errorf("inset white background alpha = %d, want 0", a)
	}
	if a := alphaAt(img, 25, 25); a != 255 {
		t.Errorf("artwork alpha = %d", a)
	}
}
