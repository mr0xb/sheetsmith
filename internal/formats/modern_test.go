package formats

import (
	"context"
	"image"
	"os"
	"path/filepath"
	"testing"
)

// SHEETSMITH_SAMPLES points at a folder of sample files (optional).
func TestModernFormats(t *testing.T) {
	dir := os.Getenv("SHEETSMITH_SAMPLES")
	if dir == "" {
		t.Skip("set SHEETSMITH_SAMPLES to run")
	}
	for _, name := range []string{"photo.avif", "photo.heic", "photo-raw.psd", "photo-rle.psd", "sticker.psd",
		"real/test8.heic", "real/test_exif.heic", "real/test8.avif", "real/test_rot.avif"} {
		p := filepath.Join(dir, name)
		if _, err := os.Stat(p); err != nil {
			continue
		}
		img, err := Load(context.Background(), p, DefaultOptions)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		t.Logf("%s: %v", name, img.Bounds())
	}
}

// A tiny RGBA PSD built in memory, RLE compressed, with an alpha channel.
func TestPSDSynthetic(t *testing.T) {
	w, h := 3, 2
	var b []byte
	put16 := func(v int) { b = append(b, byte(v>>8), byte(v)) }
	put32 := func(v int) { b = append(b, byte(v>>24), byte(v>>16), byte(v>>8), byte(v)) }
	b = append(b, "8BPS"...)
	put16(1)
	b = append(b, 0, 0, 0, 0, 0, 0)
	put16(4) // RGBA
	put32(h)
	put32(w)
	put16(8)
	put16(3) // RGB
	put32(0) // color mode data
	put32(0) // resources
	put32(0) // layers
	put16(1) // RLE
	// each row: "repeat next byte 3 times" = [-2, value]
	vals := [4]byte{200, 100, 50, 128}
	for c := 0; c < 4; c++ {
		for y := 0; y < h; y++ {
			put16(2)
		}
	}
	for c := 0; c < 4; c++ {
		for y := 0; y < h; y++ {
			b = append(b, 0xFE, vals[c])
		}
	}
	p := filepath.Join(t.TempDir(), "x.psd")
	os.WriteFile(p, b, 0o644)
	img, err := Load(context.Background(), p, DefaultOptions)
	if err != nil {
		t.Fatal(err)
	}
	n := img.(*image.NRGBA)
	if n.Bounds().Dx() != 3 || n.Pix[0] != 200 || n.Pix[1] != 100 || n.Pix[2] != 50 || n.Pix[3] != 128 {
		t.Fatalf("got %v %v", n.Bounds(), n.Pix[:4])
	}
}
