package formats

import (
	"image"
	"io"

	"github.com/gen2brain/avif"
	"github.com/gen2brain/heic"
)

// AVIF (libavif + dav1d) and HEIC (iPhone photos) decoders. Both run as
// WebAssembly (no cgo); if libavif/libheif are installed system-wide they
// are used instead for speed. Both apply the image's rotation themselves.
func init() {
	RegisterRaster(70, "avif", "AVIF", []string{"avif"}, func(r io.Reader) (image.Image, error) { return avif.Decode(r) })
	RegisterRaster(80, "heic", "HEIC / HEIF (iPhone)", []string{"heic", "heif"}, heic.Decode)
}
