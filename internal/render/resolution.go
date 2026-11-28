package render

import (
	"math"

	"sheetsmith/internal/params"
)

// SourceDPI returns a sticker's effective print resolution: how many source
// pixels land on each printed inch, for a sw×sh pixel source placed with
// transform in a cell cellW×cellH points in size. cellW and cellH must be
// in the sticker's own orientation (the size RenderCell composes against).
//
// It uses the same placement as RenderCell, so fit mode, zoom, rotation and
// the die-cut inset all count: cropping or zooming in spreads fewer source
// pixels over the cell and lowers the result. With Stretch, the more
// enlarged axis decides. Returns 0 when the size is unknown.
func SourceDPI(sw, sh, cellW, cellH float64, transform params.Values) float64 {
	t := params.Normalize(TransformSpecs(), transform)
	// Work at 1 px per point; the die-cut inset scales with resolution.
	if dc, ok := dieCutFrom(t, 1); ok {
		inset := math.Min(dc.widthPx, math.Min(cellW, cellH)/3)
		cellW, cellH = cellW-2*inset, cellH-2*inset
	}
	if sw <= 0 || sh <= 0 || cellW <= 0 || cellH <= 0 {
		return 0
	}
	k := SourceScale(sw, sh, cellW, cellH, t) // points per source pixel
	if k <= 0 {
		return 0
	}
	return 72 / k
}
