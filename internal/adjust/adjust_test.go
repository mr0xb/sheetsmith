package adjust

import (
	"image"
	"testing"

	"sheetsmith/internal/params"
)

func solid(r, g, b uint8) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = r, g, b, 255
	}
	return img
}

// Adjustments whose job includes editing transparency.
var changesAlpha = map[string]bool{"remove-background": true}

// Every registered adjustment must be a no-op at its neutral values or at
// least not crash, and must keep alpha untouched.
func TestAllAdjustmentsRun(t *testing.T) {
	for _, info := range All() {
		img := solid(120, 80, 200)
		a, _ := Get(info.ID)
		a.Apply(img, params.Normalize(info.Params, nil), Context{PxPerPt: 2})
		if img.Pix[3] != 255 && !changesAlpha[info.ID] {
			t.Errorf("%s changed alpha", info.ID)
		}
	}
}

func TestNeutralIsIdentity(t *testing.T) {
	neutral := []string{"brightness-contrast", "exposure", "levels", "hue-saturation", "vibrance", "white-balance", "color-balance"}
	for _, id := range neutral {
		a, _ := Get(id)
		img := solid(120, 80, 200)
		a.Apply(img, params.Normalize(a.Info().Params, nil), Context{PxPerPt: 1})
		for c, want := range []uint8{120, 80, 200} {
			if d := int(img.Pix[c]) - int(want); d < -1 || d > 1 {
				t.Errorf("%s: channel %d = %d, want %d", id, c, img.Pix[c], want)
			}
		}
	}
}

func TestBrightnessBrightens(t *testing.T) {
	a, _ := Get("brightness-contrast")
	img := solid(100, 100, 100)
	a.Apply(img, params.Normalize(a.Info().Params, params.Values{"brightness": 50.0}), Context{})
	if img.Pix[0] <= 100 {
		t.Fatalf("got %d", img.Pix[0])
	}
}
