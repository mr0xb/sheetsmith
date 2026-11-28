package formats

import (
	"context"
	"image"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"os"

	"golang.org/x/image/bmp"
	"golang.org/x/image/tiff"
	"golang.org/x/image/webp"
)

// rasterDecoder adapts a standard func(io.Reader) decoder.
type rasterDecoder struct {
	info   Info
	decode func(io.Reader) (image.Image, error)
	// post runs after decoding with the raw file, e.g. to apply EXIF orientation.
	post func(img image.Image, f io.ReadSeeker) image.Image
}

func (d rasterDecoder) Info() Info { return d.info }

func (d rasterDecoder) Decode(_ context.Context, path string, _ Options) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, err := d.decode(f)
	if err != nil {
		return nil, err
	}
	if d.post != nil {
		if _, err := f.Seek(0, io.SeekStart); err == nil {
			img = d.post(img, f)
		}
	}
	return img, nil
}

// RegisterRaster registers a simple raster format in one call.
func RegisterRaster(order int, id, name string, exts []string, decode func(io.Reader) (image.Image, error)) {
	Register(order, rasterDecoder{info: Info{ID: id, Name: name, Extensions: exts}, decode: decode})
}

func init() {
	Register(10, rasterDecoder{
		info:   Info{ID: "jpeg", Name: "JPEG", Extensions: []string{"jpg", "jpeg", "jpe", "jfif"}},
		decode: jpeg.Decode,
		post:   applyEXIFOrientation,
	})
	RegisterRaster(20, "png", "PNG", []string{"png"}, png.Decode)
	RegisterRaster(30, "webp", "WebP", []string{"webp"}, webp.Decode)
	RegisterRaster(40, "bmp", "Bitmap", []string{"bmp", "dib"}, bmp.Decode)
	RegisterRaster(50, "tiff", "TIFF", []string{"tif", "tiff"}, tiff.Decode)
	RegisterRaster(60, "gif", "GIF", []string{"gif"}, gif.Decode)
}
