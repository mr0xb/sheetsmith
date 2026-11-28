package editor

import (
	"math"

	"sheetsmith/internal/document"
	"sheetsmith/internal/formats"
	"sheetsmith/internal/layout"
	"sheetsmith/internal/render"
)

// Print resolution thresholds (effective DPI). Below LowDPI a sticker is
// likely to print soft; below VeryLowDPI visibly blurry or pixelated.
// frontend/src/lib/resolution.ts mirrors these for its messages (a test
// checks they match).
const (
	LowDPI     = 150
	VeryLowDPI = 100
)

// Resolution levels reported in StickerView.DPIWarning.
const (
	DPILow     = "low"
	DPIVeryLow = "very-low"
)

// Resolution is a sticker's effective print resolution (see
// render.SourceDPI), embedded in StickerView.
type Resolution struct {
	// EffectiveDPI is the source pixels per printed inch, rounded. 0 when
	// unknown: still loading, not on the sheet, or a vector file.
	EffectiveDPI int    `json:"effectiveDpi"`
	DPIWarning   string `json:"dpiWarning,omitempty"` // "", DPILow or DPIVeryLow
	Vector       bool   `json:"vector,omitempty"`     // SVG/PDF/AI source: never warned about
}

// resolution computes a placed sticker's effective DPI from its full-size
// source (exports reload the original, so the working copy doesn't count).
func (e *Editor) resolution(s *document.Sticker, cell layout.Cell, onSheet bool) Resolution {
	if isVector(s.Source) {
		return Resolution{Vector: true}
	}
	if !onSheet {
		return Resolution{}
	}
	w, h, ok := e.sources.size(s.Source)
	if !ok {
		return Resolution{}
	}
	// DPI is measured in the sticker's own orientation, so a sticker that
	// auto-pack turned 90° uses its upright size, not its footprint.
	up := cell.Upright().Rect
	return resolutionFor(float64(w), float64(h), up.W, up.H, s)
}

func resolutionFor(sw, sh, cellW, cellH float64, s *document.Sticker) Resolution {
	dpi := int(math.Round(render.SourceDPI(sw, sh, cellW, cellH, s.Transform)))
	r := Resolution{EffectiveDPI: dpi}
	switch {
	case dpi <= 0:
		r.EffectiveDPI = 0
	case dpi < VeryLowDPI:
		r.DPIWarning = DPIVeryLow
	case dpi < LowDPI:
		r.DPIWarning = DPILow
	}
	return r
}

// isVector reports whether a file is decoded by a vector format (SVG, PDF,
// AI): those are rasterized at print resolution, so they have no pixel limit.
func isVector(path string) bool {
	d, ok := formats.ForPath(path)
	return ok && d.Info().Vector
}
