package pdfdoc

import (
	"image"
	"image/color"
)

// rgbImage exposes packed RGB bytes as an opaque image for the JPEG encoder.
type rgbImage struct {
	rgb  []byte
	w, h int
}

func (m *rgbImage) ColorModel() color.Model { return color.RGBAModel }
func (m *rgbImage) Bounds() image.Rectangle { return image.Rect(0, 0, m.w, m.h) }
func (m *rgbImage) At(x, y int) color.Color {
	i := (y*m.w + x) * 3
	return color.RGBA{m.rgb[i], m.rgb[i+1], m.rgb[i+2], 255}
}
