package formats

import (
	"encoding/binary"
	"image"
	"io"

	"sheetsmith/internal/imgutil"
)

// applyEXIFOrientation rotates/flips phone photos so they appear upright.
func applyEXIFOrientation(img image.Image, r io.ReadSeeker) image.Image {
	o := readJPEGOrientation(r)
	if o <= 1 || o > 8 {
		return img
	}
	return imgutil.Orient(imgutil.ToNRGBA(img), o)
}

// readJPEGOrientation returns the EXIF orientation tag (1-8), or 0 if absent.
func readJPEGOrientation(r io.Reader) int {
	var hdr [2]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil || hdr != [2]byte{0xFF, 0xD8} {
		return 0
	}
	for {
		var m [4]byte
		if _, err := io.ReadFull(r, m[:]); err != nil || m[0] != 0xFF {
			return 0
		}
		marker := m[1]
		size := int(binary.BigEndian.Uint16(m[2:])) - 2
		if size < 0 || marker == 0xDA { // start of scan: no more metadata
			return 0
		}
		seg := make([]byte, size)
		if _, err := io.ReadFull(r, seg); err != nil {
			return 0
		}
		if marker == 0xE1 && len(seg) > 14 && string(seg[:6]) == "Exif\x00\x00" {
			return parseTIFFOrientation(seg[6:])
		}
	}
}

func parseTIFFOrientation(b []byte) int {
	if len(b) < 8 {
		return 0
	}
	var bo binary.ByteOrder
	switch string(b[:2]) {
	case "II":
		bo = binary.LittleEndian
	case "MM":
		bo = binary.BigEndian
	default:
		return 0
	}
	off := int(bo.Uint32(b[4:8]))
	if off+2 > len(b) {
		return 0
	}
	n := int(bo.Uint16(b[off:]))
	for i := 0; i < n; i++ {
		e := off + 2 + i*12
		if e+12 > len(b) {
			return 0
		}
		if bo.Uint16(b[e:]) == 0x0112 {
			return int(bo.Uint16(b[e+8:]))
		}
	}
	return 0
}
