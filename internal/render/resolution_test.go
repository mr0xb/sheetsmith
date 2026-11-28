package render

import (
	"math"
	"testing"

	"sheetsmith/internal/params"
)

func TestSourceDPI(t *testing.T) {
	const in = 72.0
	for _, tc := range []struct {
		name   string
		sw, sh float64
		cw, ch float64 // points
		tr     params.Values
		want   float64
	}{
		// 600 px across a 2 in square: 300 DPI whatever the fit.
		{"square cover", 600, 600, 2 * in, 2 * in, nil, 300},
		{"square contain", 600, 600, 2 * in, 2 * in, params.Values{"fit": "contain"}, 300},
		// Cover crops a 1200×600 image to its middle 600×600 for a square cell.
		{"wide cover crops", 1200, 600, 2 * in, 2 * in, params.Values{"fit": "cover"}, 300},
		// Contain fits 1200 px across 2 in: 600 DPI.
		{"wide contain", 1200, 600, 2 * in, 2 * in, params.Values{"fit": "contain"}, 600},
		// Stretch: the short side (600 px over 2 in) is enlarged the most.
		{"wide stretch", 1200, 600, 2 * in, 2 * in, params.Values{"fit": "stretch"}, 300},
		// Zooming in 200% halves the pixels per inch; zooming out doubles them.
		{"zoom 200", 600, 600, 2 * in, 2 * in, params.Values{"zoom": 200.0}, 150},
		{"zoom 50", 600, 600, 2 * in, 2 * in, params.Values{"zoom": 50.0}, 600},
		// A 90° rotation of a wide image into a tall cell with cover.
		{"rotated", 1200, 600, 1 * in, 2 * in, params.Values{"rotation": 90.0}, 600},
		// Cover a 4×6 in portrait cell with a 3000×2000 landscape photo:
		// its 2000 px height must span 6 in (the sides are cropped).
		{"photo cover", 3000, 2000, 4 * in, 6 * in, nil, 2000.0 / 6},
		// Die-cut: the artwork shrinks by the outline width on each side
		// (0.25 in), so 600 px cover 1.5 in.
		{"die-cut inset", 600, 600, 2 * in, 2 * in, params.Values{"dieCut": true, "dieCutWidth": 18.0}, 400},
		// Flips don't change anything.
		{"flipped", 600, 600, 2 * in, 2 * in, params.Values{"flipH": true, "flipV": true}, 300},
		// Unknown sizes.
		{"no source", 0, 0, 2 * in, 2 * in, nil, 0},
		{"no cell", 600, 600, 0, 0, nil, 0},
	} {
		got := SourceDPI(tc.sw, tc.sh, tc.cw, tc.ch, tc.tr)
		if math.Abs(got-tc.want) > 0.01 {
			t.Errorf("%s: %.2f DPI, want %.2f", tc.name, got, tc.want)
		}
	}
}

func TestSourceDPIRotation45(t *testing.T) {
	// Placement fits the rotated image's bounding box to the cell, so at 45°
	// a square source is drawn √2 smaller: 300 → 424 DPI.
	got := SourceDPI(600, 600, 144, 144, params.Values{"rotation": 45.0})
	if math.Abs(got-300*math.Sqrt2) > 0.01 {
		t.Fatalf("%.2f DPI", got)
	}
}
