// Package formats loads image files into memory.
//
// To support a new file type, add a file to this package (or any package
// imported by main) that registers a Decoder in init(). For simple raster
// formats with a func(io.Reader) (image.Image, error) decoder, use
// RegisterRaster and you are done in one line; see raster.go.
package formats

import (
	"context"
	"errors"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"

	"sheetsmith/internal/registry"
)

// Info describes a decoder to the UI (used for file-dialog filters).
type Info struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Extensions []string `json:"extensions"` // lowercase, without dot
	Vector     bool     `json:"vector"`     // rasterized at Options.DPI on load
}

// Options are hints passed to decoders.
type Options struct {
	// DPI to rasterize vector formats (PDF, AI, SVG...) at.
	DPI float64
	// MaxPixels caps the decoded long edge for vector formats, to keep memory sane.
	MaxPixels int
}

// DefaultOptions are suitable for print-quality output.
var DefaultOptions = Options{DPI: 300, MaxPixels: 6000}

// Decoder turns a file into an image.
type Decoder interface {
	Info() Info
	// Decode returns the image. If the file was only partly understood
	// (unsupported features, extra pages...), return the image together with
	// a *Warning; the image is used and the message is shown to the user.
	Decode(ctx context.Context, path string, opt Options) (image.Image, error)
}

// Warning is a non-fatal decode problem. Decoders return it alongside a
// valid image.
type Warning struct{ Message string }

func (w *Warning) Error() string { return w.Message }

// AsWarning reports whether err is (or wraps) a *Warning.
func AsWarning(err error) (*Warning, bool) {
	var w *Warning
	ok := errors.As(err, &w)
	return w, ok
}

var (
	decoders = registry.New[Decoder]("format")
	byExt    = map[string]Decoder{}
)

// Register adds a decoder. Later registrations for the same extension win,
// so a higher-quality decoder (e.g. a libvips plugin) can override a built-in.
func Register(order int, d Decoder) {
	info := d.Info()
	decoders.Register(info.ID, order, d)
	for _, ext := range info.Extensions {
		byExt[strings.ToLower(ext)] = d
	}
}

// All returns every registered decoder's info.
func All() []Info {
	ds := decoders.All()
	out := make([]Info, len(ds))
	for i, d := range ds {
		out[i] = d.Info()
	}
	return out
}

// Extensions returns every supported extension.
func Extensions() []string {
	var out []string
	for _, info := range All() {
		out = append(out, info.Extensions...)
	}
	return out
}

// ForPath finds the decoder for a file by extension.
func ForPath(path string) (Decoder, bool) {
	ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(path)), ".")
	d, ok := byExt[ext]
	return d, ok
}

// Supported reports whether the file's extension has a decoder.
func Supported(path string) bool {
	_, ok := ForPath(path)
	return ok
}

// Load decodes a file with the matching decoder. A non-nil image may come
// with a *Warning error (see AsWarning).
func Load(ctx context.Context, path string, opt Options) (image.Image, error) {
	d, ok := ForPath(path)
	if !ok {
		return nil, fmt.Errorf("%s: unsupported file type", filepath.Base(path))
	}
	img, err := d.Decode(ctx, path, opt)
	if err != nil {
		if _, ok := AsWarning(err); ok && img != nil {
			return img, err
		}
		// Files are often renamed with the wrong extension (a JPEG saved as
		// .heic, a PNG as .jpg). Fall back to detecting the real format.
		if sniffed, serr := sniff(path); serr == nil {
			return sniffed, nil
		}
		return nil, fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	return img, nil
}

// sniff decodes a file by its content using the standard library's format
// registry (JPEG, PNG, GIF, BMP, TIFF, WebP are registered by their packages).
func sniff(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	return img, err
}
