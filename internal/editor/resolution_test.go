package editor

import (
	"image/color"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"testing"

	"sheetsmith/internal/document"
	"sheetsmith/internal/params"
)

func TestEffectiveDPIInView(t *testing.T) {
	dir := t.TempDir()
	blue := color.NRGBA{40, 90, 200, 255}
	paths := []string{
		writePNG(t, dir, "sharp.png", 600, 600, blue),  // 300 DPI in a 2 in cell
		writePNG(t, dir, "soft.png", 250, 250, blue),   // 125: low
		writePNG(t, dir, "blurry.png", 150, 150, blue), // 75: very low
		writePNG(t, dir, "huge.png", 3000, 3000, blue), // beyond the working copy: 1500
	}
	svg := filepath.Join(dir, "logo.svg")
	writeFile(t, svg, []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><rect width="10" height="10"/></svg>`))
	paths = append(paths, svg)

	e := New(nil)
	if _, err := e.SetLayout(document.LayoutConfig{Type: "grid", Values: params.Values{
		"sizing": "fixed", "cellW": 144.0, "cellH": 144.0,
	}}, Change{}); err != nil {
		t.Fatal(err)
	}
	res := e.Import(paths, -1)
	waitAll(t, e)

	want := map[string]Resolution{
		"sharp.png":  {EffectiveDPI: 300},
		"soft.png":   {EffectiveDPI: 125, DPIWarning: DPILow},
		"blurry.png": {EffectiveDPI: 75, DPIWarning: DPIVeryLow},
		"huge.png":   {EffectiveDPI: 1500},
		"logo.svg":   {Vector: true},
	}
	for _, s := range e.State().Stickers {
		if got := s.Resolution; got != want[s.Name] {
			t.Errorf("%s: %+v, want %+v", s.Name, got, want[s.Name])
		}
	}

	// Zooming in to 200% halves it: 300 → 150, right at the threshold (no warning).
	v, err := e.SetTransform(res.Added[0], params.Values{"zoom": 200.0}, Change{})
	if err != nil {
		t.Fatal(err)
	}
	if r := v.Stickers[0].Resolution; r.EffectiveDPI != 150 || r.DPIWarning != "" {
		t.Errorf("zoom 200%%: %+v", r)
	}
	v, _ = e.SetTransform(res.Added[0], params.Values{"zoom": 201.0}, Change{})
	if r := v.Stickers[0].Resolution; r.DPIWarning != DPILow {
		t.Errorf("zoom 201%%: %+v", r)
	}

	// Off the sheet there's nothing to print.
	v, _ = e.MoveSticker(res.Added[2], -1)
	for _, s := range v.Stickers {
		if s.ID == res.Added[2] && s.Resolution != (Resolution{}) {
			t.Errorf("off-sheet: %+v", s.Resolution)
		}
	}
}

func TestResolutionThresholds(t *testing.T) {
	s := &document.Sticker{}
	for dpi, want := range map[float64]string{300: "", 150: "", 149.4: DPILow, 100: DPILow, 99.4: DPIVeryLow, 10: DPIVeryLow} {
		// A 1 in square cell: the source width is the DPI.
		if got := resolutionFor(dpi, dpi, 72, 72, s).DPIWarning; got != want {
			t.Errorf("%v DPI: %q, want %q", dpi, got, want)
		}
	}
}

// The frontend's copy of the thresholds (used in messages) must match.
func TestFrontendThresholdsMatch(t *testing.T) {
	b, err := os.ReadFile("../../frontend/src/lib/resolution.ts")
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]int{"LOW_DPI": LowDPI, "VERY_LOW_DPI": VeryLowDPI} {
		m := regexp.MustCompile(`export const ` + name + ` = (\d+)`).FindSubmatch(b)
		if m == nil {
			t.Fatalf("%s not found in resolution.ts", name)
		}
		if got, _ := strconv.Atoi(string(m[1])); got != want {
			t.Errorf("resolution.ts %s = %d, Go has %d", name, got, want)
		}
	}
}
