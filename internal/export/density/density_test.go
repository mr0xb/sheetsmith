package density

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"testing"
)

func testImage() image.Image {
	img := image.NewNRGBA(image.Rect(0, 0, 37, 23))
	for y := 0; y < 23; y++ {
		for x := 0; x < 37; x++ {
			img.Set(x, y, color.NRGBA{uint8(x * 7), uint8(y * 11), 128, uint8(200 + x)})
		}
	}
	return img
}

func encodePNG(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, testImage()); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func encodeJPEG(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, testImage(), &jpeg.Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

type chunk struct {
	typ  string
	data []byte
}

// pngChunks parses a PNG, checking every chunk's CRC.
func pngChunks(t *testing.T, b []byte) []chunk {
	t.Helper()
	if !bytes.HasPrefix(b, pngSignature) {
		t.Fatal("missing PNG signature")
	}
	var out []chunk
	for pos := 8; pos < len(b); {
		if pos+12 > len(b) {
			t.Fatalf("truncated chunk at %d", pos)
		}
		n := int(binary.BigEndian.Uint32(b[pos:]))
		body := b[pos+4 : pos+8+n]
		if got, want := binary.BigEndian.Uint32(b[pos+8+n:]), crc32.ChecksumIEEE(body); got != want {
			t.Fatalf("chunk %s: CRC %08x, want %08x", body[:4], got, want)
		}
		out = append(out, chunk{string(body[:4]), body[4:]})
		pos += 12 + n
	}
	return out
}

func checkPHYs(t *testing.T, b []byte, wantPPM uint32) {
	t.Helper()
	cs := pngChunks(t, b)
	if cs[0].typ != "IHDR" || cs[1].typ != "pHYs" || cs[len(cs)-1].typ != "IEND" {
		t.Fatalf("chunk order: %v", chunkTypes(cs))
	}
	n := 0
	for _, c := range cs {
		if c.typ == "pHYs" {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("%d pHYs chunks, want 1", n)
	}
	p := cs[1].data
	if len(p) != 9 {
		t.Fatalf("pHYs is %d bytes", len(p))
	}
	x, y := binary.BigEndian.Uint32(p), binary.BigEndian.Uint32(p[4:])
	if x != wantPPM || y != wantPPM || p[8] != 1 {
		t.Fatalf("pHYs = %d×%d unit %d, want %d unit 1", x, y, p[8], wantPPM)
	}
	img, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if img.Bounds() != testImage().Bounds() {
		t.Fatalf("decoded size %v", img.Bounds())
	}
}

func chunkTypes(cs []chunk) []string {
	var s []string
	for _, c := range cs {
		s = append(s, c.typ)
	}
	return s
}

func TestPixelsPerMetre(t *testing.T) {
	for dpi, want := range map[float64]uint32{72: 2835, 96: 3780, 150: 5906, 300: 11811, 600: 23622} {
		if got := PixelsPerMetre(dpi); got != want {
			t.Errorf("%v DPI = %d px/m, want %d", dpi, got, want)
		}
	}
}

func TestSetPNG(t *testing.T) {
	orig := encodePNG(t)
	out, err := SetPNG(orig, 300)
	if err != nil {
		t.Fatal(err)
	}
	checkPHYs(t, out, 11811)
	if len(out) != len(orig)+21 {
		t.Fatalf("grew by %d bytes, want 21", len(out)-len(orig))
	}
	// Pixels are untouched.
	a, _ := png.Decode(bytes.NewReader(orig))
	b, _ := png.Decode(bytes.NewReader(out))
	if !bytes.Equal(a.(*image.NRGBA).Pix, b.(*image.NRGBA).Pix) {
		t.Fatal("pixels changed")
	}
	// Setting it again replaces the chunk instead of adding a second one.
	again, err := SetPNG(out, 600)
	if err != nil {
		t.Fatal(err)
	}
	checkPHYs(t, again, 23622)
	if len(again) != len(out) {
		t.Fatal("re-setting changed the file length")
	}
}

func TestSetPNGMovesLatePHYs(t *testing.T) {
	// An existing pHYs further down is dropped; the new one goes right
	// after IHDR and other chunks keep their order.
	orig := encodePNG(t)
	ihdrEnd := 8 + 25
	text := []byte{0, 0, 0, 3, 't', 'E', 'X', 't', 'a', 0, 'b'}
	text = binary.BigEndian.AppendUint32(text, crc32.ChecksumIEEE(text[4:]))
	var in []byte
	in = append(in, orig[:ihdrEnd]...)
	in = append(in, text...)
	in = append(in, PNGChunk(72)...)
	in = append(in, orig[ihdrEnd:]...)
	out, err := SetPNG(in, 150)
	if err != nil {
		t.Fatal(err)
	}
	checkPHYs(t, out, 5906)
	if got := chunkTypes(pngChunks(t, out))[:3]; got[2] != "tEXt" {
		t.Fatalf("chunks %v", got)
	}
}

func TestSetPNGRejects(t *testing.T) {
	if _, err := SetPNG([]byte("GIF89a....."), 300); err == nil {
		t.Error("accepted a GIF")
	}
	if _, err := SetPNG(encodePNG(t)[:20], 300); err == nil {
		t.Error("accepted a truncated IHDR")
	}
	if _, err := SetPNG(encodePNG(t), 0); err == nil {
		t.Error("accepted 0 DPI")
	}
}

// checkJFIF checks a JPEG's APP0 JFIF fields and that it still decodes.
func checkJFIF(t *testing.T, b []byte, wantDPI uint16) {
	t.Helper()
	if b[0] != 0xFF || b[1] != 0xD8 {
		t.Fatal("missing SOI")
	}
	if b[2] != 0xFF || b[3] != 0xE0 {
		t.Fatalf("first marker %02x%02x, want APP0", b[2], b[3])
	}
	seg := b[4:]
	if n := binary.BigEndian.Uint16(seg); n != 16 {
		t.Fatalf("APP0 length %d", n)
	}
	if string(seg[2:7]) != "JFIF\x00" {
		t.Fatalf("identifier %q", seg[2:7])
	}
	if seg[7] != 1 || seg[8] != 2 {
		t.Fatalf("version %d.%02d", seg[7], seg[8])
	}
	x, y := binary.BigEndian.Uint16(seg[10:]), binary.BigEndian.Uint16(seg[12:])
	if seg[9] != 1 || x != wantDPI || y != wantDPI {
		t.Fatalf("density %d×%d unit %d, want %d DPI", x, y, seg[9], wantDPI)
	}
	if seg[14] != 0 || seg[15] != 0 {
		t.Fatal("unexpected thumbnail")
	}
	img, err := jpeg.Decode(bytes.NewReader(b))
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if img.Bounds() != testImage().Bounds() {
		t.Fatalf("decoded size %v", img.Bounds())
	}
}

func TestSetJPEG(t *testing.T) {
	orig := encodeJPEG(t)
	if orig[2] == 0xFF && orig[3] == 0xE0 {
		t.Log("Go's encoder now writes APP0 itself; the update path is used")
	}
	out, err := SetJPEG(orig, 300)
	if err != nil {
		t.Fatal(err)
	}
	checkJFIF(t, out, 300)
	if !bytes.Equal(out[20:], orig[2:]) {
		t.Fatal("rest of the file changed")
	}
	// An existing JFIF segment is updated in place.
	again, err := SetJPEG(out, 600)
	if err != nil {
		t.Fatal(err)
	}
	checkJFIF(t, again, 600)
	if len(again) != len(out) {
		t.Fatal("re-setting changed the file length")
	}
	// Pixels decode the same.
	a, _ := jpeg.Decode(bytes.NewReader(orig))
	b, _ := jpeg.Decode(bytes.NewReader(again))
	if !bytes.Equal(a.(*image.YCbCr).Y, b.(*image.YCbCr).Y) {
		t.Fatal("pixels changed")
	}
}

func TestSetJPEGAspectOnlyUnits(t *testing.T) {
	// JFIF written by other tools often says "units 0" (aspect ratio only).
	orig := encodeJPEG(t)
	seg := JPEGSegment(1)
	seg[11] = 0
	in := append(append(append([]byte{}, orig[:2]...), seg...), orig[2:]...)
	out, err := SetJPEG(in, 150)
	if err != nil {
		t.Fatal(err)
	}
	checkJFIF(t, out, 150)
	if len(out) != len(in) {
		t.Fatal("added a second APP0")
	}
}

func TestSetJPEGRejects(t *testing.T) {
	if _, err := SetJPEG(encodePNG(t), 300); err == nil {
		t.Error("accepted a PNG")
	}
	if _, err := SetJPEG(encodeJPEG(t), 70000); err == nil {
		t.Error("accepted 70000 DPI")
	}
}

// oneByte writes to w one byte per call, like a worst-case encoder.
type oneByte struct{ w io.Writer }

func (o oneByte) Write(p []byte) (int, error) {
	for i := range p {
		if _, err := o.w.Write(p[i : i+1]); err != nil {
			return i, err
		}
	}
	return len(p), nil
}

func TestWriters(t *testing.T) {
	for _, tc := range []struct {
		name   string
		encode func(io.Writer) error
		wrap   func(io.Writer) *Writer
		check  func(*testing.T, []byte)
	}{
		{"png", func(w io.Writer) error { return png.Encode(w, testImage()) },
			func(w io.Writer) *Writer { return NewPNGWriter(w, 600) },
			func(t *testing.T, b []byte) { checkPHYs(t, b, 23622) }},
		{"jpeg", func(w io.Writer) error { return jpeg.Encode(w, testImage(), nil) },
			func(w io.Writer) *Writer { return NewJPEGWriter(w, 600) },
			func(t *testing.T, b []byte) { checkJFIF(t, b, 600) }},
	} {
		for _, slow := range []bool{false, true} {
			var out bytes.Buffer
			mw := tc.wrap(&out)
			var w io.Writer = mw
			if slow {
				w = oneByte{mw}
			}
			if err := tc.encode(w); err != nil {
				t.Fatalf("%s: %v", tc.name, err)
			}
			if err := mw.Flush(); err != nil {
				t.Fatalf("%s: %v", tc.name, err)
			}
			tc.check(t, out.Bytes())
		}
	}
}

func TestWriterEarlyEnd(t *testing.T) {
	var out bytes.Buffer
	w := NewPNGWriter(&out, 300)
	w.Write(pngSignature)
	if err := w.Flush(); err == nil {
		t.Fatal("no error for a stream without IHDR")
	}
	if _, err := w.Write([]byte{1}); err == nil {
		t.Fatal("write after a failed header succeeded")
	}
}
