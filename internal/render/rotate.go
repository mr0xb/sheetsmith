package render

import "image"

// Quarter turns for stickers that auto-pack placed rotated
// (layout.Cell.Rotated): the sticker is rendered upright and the finished
// pixels are turned, so the artwork, its shape mask, border and die-cut
// outline all turn together.

// rotateCW returns img turned a quarter turn clockwise.
func rotateCW(img *image.NRGBA) *image.NRGBA {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	out := image.NewNRGBA(image.Rect(0, 0, h, w))
	for y := 0; y < h; y++ {
		row := img.Pix[y*img.Stride : y*img.Stride+w*4]
		dx := (h - 1 - y) * 4 // source row y becomes destination column h-1-y
		for x := 0; x < w; x++ {
			copy(out.Pix[x*out.Stride+dx:x*out.Stride+dx+4], row[x*4:x*4+4])
		}
	}
	return out
}

// rotateCoverageCW turns a w×h coverage field a quarter turn clockwise
// (nil stays nil).
func rotateCoverageCW(cov []float32, w, h int) []float32 {
	if cov == nil {
		return nil
	}
	out := make([]float32, len(cov))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			out[x*h+(h-1-y)] = cov[y*w+x]
		}
	}
	return out
}
