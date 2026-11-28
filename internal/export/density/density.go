// Package density records an image's print resolution in PNG and JPEG
// files, so other apps open an exported page at its true physical size.
//
// Go's image/png and image/jpeg encoders write no resolution at all, and
// most apps then assume 72 or 96 DPI (a 300 DPI Letter page would open as
// a 35 × 46 in image). This package adds it after encoding:
//
//   - PNG: a pHYs chunk (pixels per metre, unit 1) right after IHDR.
//   - JPEG: a JFIF APP0 segment (units 1 = dots per inch) right after SOI.
//
// SetPNG/SetJPEG rewrite complete files in memory; NewPNGWriter and
// NewJPEGWriter do the same while streaming an encoder's output, holding
// only the file header.
package density

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"io"
	"math"
)

var pngSignature = []byte("\x89PNG\r\n\x1a\n")

const inchesPerMetre = 1 / 0.0254

// PixelsPerMetre converts DPI to the pHYs unit, rounded to the nearest whole
// pixel per metre (300 DPI = 11811).
func PixelsPerMetre(dpi float64) uint32 {
	return uint32(math.Round(dpi * inchesPerMetre))
}

// PNGChunk returns a complete pHYs chunk (length, type, data, CRC) for dpi
// in both directions.
func PNGChunk(dpi float64) []byte {
	ppm := PixelsPerMetre(dpi)
	c := make([]byte, 0, 21)
	c = binary.BigEndian.AppendUint32(c, 9)
	c = append(c, "pHYs"...)
	c = binary.BigEndian.AppendUint32(c, ppm) // X pixels per unit
	c = binary.BigEndian.AppendUint32(c, ppm) // Y pixels per unit
	c = append(c, 1)                          // unit: metre
	return binary.BigEndian.AppendUint32(c, crc32.ChecksumIEEE(c[4:]))
}

// SetPNG returns a copy of a PNG file with its resolution set to dpi: any
// existing pHYs chunk is removed and a new one is placed right after IHDR.
// data may also be just the start of a file (signature + IHDR + any whole
// chunks); the rest is copied unchanged.
func SetPNG(data []byte, dpi float64) ([]byte, error) {
	if err := checkDPI(dpi); err != nil {
		return nil, err
	}
	if !bytes.HasPrefix(data, pngSignature) {
		return nil, errors.New("density: not a PNG file")
	}
	pos := len(pngSignature)
	ihdrEnd, ok := chunkEnd(data, pos)
	if !ok || string(data[pos+4:pos+8]) != "IHDR" {
		return nil, errors.New("density: PNG does not start with an IHDR chunk")
	}
	out := make([]byte, 0, len(data)+21)
	out = append(out, data[:ihdrEnd]...)
	out = append(out, PNGChunk(dpi)...)
	// Copy the remaining chunks, dropping old pHYs (only allowed before IDAT).
	pos = ihdrEnd
	for pos < len(data) {
		end, ok := chunkEnd(data, pos)
		if !ok {
			out = append(out, data[pos:]...) // truncated tail: copy as is
			break
		}
		typ := string(data[pos+4 : pos+8])
		if typ != "pHYs" {
			out = append(out, data[pos:end]...)
		}
		if typ == "IDAT" || typ == "IEND" {
			out = append(out, data[end:]...) // no pHYs can follow
			break
		}
		pos = end
	}
	return out, nil
}

// chunkEnd returns the offset just past the PNG chunk starting at pos.
func chunkEnd(data []byte, pos int) (int, bool) {
	if pos+8 > len(data) {
		return 0, false
	}
	end := pos + 12 + int(binary.BigEndian.Uint32(data[pos:]))
	if end > len(data) || end < pos {
		return 0, false
	}
	return end, true
}

// JPEGSegment returns a JFIF 1.02 APP0 segment (marker included) with dpi
// in both directions and no thumbnail.
func JPEGSegment(dpi float64) []byte {
	d := uint16(math.Round(dpi))
	s := []byte{0xFF, 0xE0, 0, 16, 'J', 'F', 'I', 'F', 0, 1, 2, 1}
	s = binary.BigEndian.AppendUint16(s, d)
	s = binary.BigEndian.AppendUint16(s, d)
	return append(s, 0, 0)
}

// SetJPEG returns a copy of a JPEG file with its resolution set to dpi. A
// JFIF APP0 segment right after SOI has its density fields updated;
// otherwise a new one is inserted there (where JFIF requires it). data may
// also be just the start of a file: SOI plus the first segment's marker, or
// the whole first segment when it is APP0.
func SetJPEG(data []byte, dpi float64) ([]byte, error) {
	if err := checkDPI(dpi); err != nil {
		return nil, err
	}
	if len(data) < 2 || data[0] != 0xFF || data[1] != 0xD8 {
		return nil, errors.New("density: not a JPEG file")
	}
	if isJFIF(data[2:]) {
		out := bytes.Clone(data)
		d := uint16(math.Round(dpi))
		out[2+11] = 1 // units: dots per inch
		binary.BigEndian.PutUint16(out[2+12:], d)
		binary.BigEndian.PutUint16(out[2+14:], d)
		return out, nil
	}
	out := make([]byte, 0, len(data)+18)
	out = append(out, data[:2]...)
	out = append(out, JPEGSegment(dpi)...)
	return append(out, data[2:]...), nil
}

// isJFIF reports whether seg starts with a JFIF APP0 segment that is long
// enough to hold the density fields.
func isJFIF(seg []byte) bool {
	if len(seg) < 18 || seg[0] != 0xFF || seg[1] != 0xE0 {
		return false
	}
	n := int(binary.BigEndian.Uint16(seg[2:]))
	return n >= 16 && n+2 <= len(seg) && string(seg[4:9]) == "JFIF\x00"
}

func checkDPI(dpi float64) error {
	if !(dpi >= 1 && dpi <= 65535) {
		return errors.New("density: DPI must be between 1 and 65535")
	}
	return nil
}

// Writer adds resolution metadata to an encoder's output as it streams
// through. Call Flush after encoding: it reports a stream too short to
// hold a header.
type Writer struct {
	w      io.Writer
	buf    []byte
	done   bool
	err    error
	dpi    float64
	header func(buf []byte) bool // reports whether buf holds the whole header
	set    func([]byte, float64) ([]byte, error)
}

// NewPNGWriter returns a writer that passes a PNG stream to w with a pHYs
// chunk for dpi inserted after IHDR. The stream must not already contain
// pHYs (Go's encoder never writes one).
func NewPNGWriter(w io.Writer, dpi float64) *Writer {
	return &Writer{w: w, dpi: dpi, set: SetPNG, header: func(b []byte) bool {
		// IHDR is 25 bytes; past 64 something is wrong and SetPNG reports it.
		_, ok := chunkEnd(b, len(pngSignature))
		return ok || len(b) >= 64
	}}
}

// NewJPEGWriter returns a writer that passes a JPEG stream to w with a JFIF
// APP0 segment for dpi after SOI (or the existing one updated).
func NewJPEGWriter(w io.Writer, dpi float64) *Writer {
	return &Writer{w: w, dpi: dpi, set: SetJPEG, header: func(b []byte) bool {
		if len(b) < 4 {
			return false
		}
		if b[2] != 0xFF || b[3] != 0xE0 {
			return true // first segment isn't APP0: insert ours before it
		}
		if len(b) < 6 {
			return false
		}
		return len(b) >= 4+int(binary.BigEndian.Uint16(b[4:])) // whole APP0
	}}
}

func (m *Writer) Write(p []byte) (int, error) {
	if m.err != nil {
		return 0, m.err
	}
	if m.done {
		n, err := m.w.Write(p)
		m.err = err
		return n, err
	}
	m.buf = append(m.buf, p...)
	if m.header(m.buf) {
		if err := m.flushHeader(); err != nil {
			return 0, err
		}
	}
	return len(p), nil
}

// Flush writes out a header still being held (only when the stream ended
// early) and returns any error from the stream.
func (m *Writer) Flush() error {
	if m.err == nil && !m.done {
		m.err = m.flushHeader()
	}
	return m.err
}

func (m *Writer) flushHeader() error {
	out, err := m.set(m.buf, m.dpi)
	if err == nil {
		_, err = m.w.Write(out)
	}
	m.buf, m.done, m.err = nil, true, err
	return err
}
