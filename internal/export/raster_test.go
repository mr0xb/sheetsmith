package export

import (
	"bytes"
	"context"
	"encoding/binary"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"testing"

	"sheetsmith/internal/layout"
	"sheetsmith/internal/params"
)

type bufCloser struct{ *bytes.Buffer }

func (bufCloser) Close() error { return nil }

// exportRaster exports a 2 × 1 in page with one sticker and returns the file.
func exportRaster(t *testing.T, id string, v params.Values) []byte {
	t.Helper()
	ex, ok := Get(id)
	if !ok {
		t.Fatalf("no %s exporter", id)
	}
	cell := layout.Cell{Rect: layout.Rect{X: 18, Y: 18, W: 36, H: 36}}
	job := Job{PageW: 144, PageH: 72, Pages: []Page{{
		Cells: []layout.Cell{cell},
		Items: []Item{{Cell: cell, Render: func(_ context.Context, s float64) (*image.NRGBA, error) {
			return image.NewNRGBA(image.Rect(0, 0, int(36*s), int(36*s))), nil
		}}},
	}}}
	var buf bytes.Buffer
	err := ex.Export(context.Background(), job, params.Normalize(Specs(ex), v), func(int) (io.WriteCloser, error) {
		return bufCloser{&buf}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if dir := os.Getenv("RASTER_OUT"); dir != "" { // for checking with exiftool/identify
		os.WriteFile(filepath.Join(dir, "page-"+v.String("dpi", "")+"."+ex.Info().Extension), buf.Bytes(), 0o644)
	}
	return buf.Bytes()
}

func TestPNGExportRecordsDPI(t *testing.T) {
	for dpi, ppm := range map[string]uint32{"150": 5906, "300": 11811, "600": 23622} {
		b := exportRaster(t, "png", params.Values{"dpi": dpi})
		cfg, err := png.DecodeConfig(bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		px := map[string]int{"150": 300, "300": 600, "600": 1200}[dpi]
		if cfg.Width != px || cfg.Height != px/2 {
			t.Fatalf("%s DPI: %d×%d px", dpi, cfg.Width, cfg.Height)
		}
		// pHYs follows the 8-byte signature and 25-byte IHDR chunk.
		c := b[33:]
		if string(c[4:8]) != "pHYs" {
			t.Fatalf("%s DPI: chunk after IHDR is %q", dpi, c[4:8])
		}
		if x, y := binary.BigEndian.Uint32(c[8:]), binary.BigEndian.Uint32(c[12:]); x != ppm || y != ppm || c[16] != 1 {
			t.Fatalf("%s DPI: pHYs %d×%d unit %d", dpi, x, y, c[16])
		}
	}
}

func TestJPEGExportRecordsDPI(t *testing.T) {
	for _, dpi := range []uint16{150, 300, 600} {
		ds := map[uint16]string{150: "150", 300: "300", 600: "600"}[dpi]
		b := exportRaster(t, "jpeg", params.Values{"dpi": ds})
		if _, err := jpeg.Decode(bytes.NewReader(b)); err != nil {
			t.Fatal(err)
		}
		if b[2] != 0xFF || b[3] != 0xE0 || string(b[6:11]) != "JFIF\x00" {
			t.Fatalf("%d DPI: no JFIF APP0 after SOI", dpi)
		}
		if b[13] != 1 || binary.BigEndian.Uint16(b[14:]) != dpi || binary.BigEndian.Uint16(b[16:]) != dpi {
			t.Fatalf("%d DPI: density %v", dpi, b[13:18])
		}
	}
}
