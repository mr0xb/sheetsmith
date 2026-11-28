package formats

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"io"
)

// PSD reads the flattened composite image that Photoshop stores at the end
// of every .psd/.psb (written when "Maximize Compatibility" is on, the
// default). Layers aren't needed for printing, so they're skipped.
func init() {
	RegisterRaster(90, "psd", "Photoshop", []string{"psd", "psb"}, decodePSD)
}

func decodePSD(r io.Reader) (image.Image, error) {
	br := bufio.NewReaderSize(r, 1<<16)
	var hdr struct {
		Sig      [4]byte
		Version  uint16
		_        [6]byte
		Channels uint16
		Height   uint32
		Width    uint32
		Depth    uint16
		Mode     uint16
	}
	if err := binary.Read(br, binary.BigEndian, &hdr); err != nil {
		return nil, err
	}
	if string(hdr.Sig[:]) != "8BPS" || (hdr.Version != 1 && hdr.Version != 2) {
		return nil, errors.New("not a Photoshop file")
	}
	psb := hdr.Version == 2
	w, h, n := int(hdr.Width), int(hdr.Height), int(hdr.Channels)
	if w <= 0 || h <= 0 || w > 30000 || h > 30000 || n < 1 {
		return nil, fmt.Errorf("unsupported size %d×%d", w, h)
	}
	if hdr.Depth != 8 && hdr.Depth != 16 {
		return nil, fmt.Errorf("%d-bit images aren't supported; save as 8 or 16 bit", hdr.Depth)
	}
	const (
		modeGray = 1
		modeRGB  = 3
		modeCMYK = 4
	)
	if hdr.Mode != modeGray && hdr.Mode != modeRGB && hdr.Mode != modeCMYK {
		return nil, fmt.Errorf("color mode %d isn't supported (use RGB, CMYK or Grayscale)", hdr.Mode)
	}

	// Skip color mode data, image resources, and layer/mask info.
	skip := func(lenBytes int) error {
		var l uint64
		if lenBytes == 8 {
			if err := binary.Read(br, binary.BigEndian, &l); err != nil {
				return err
			}
		} else {
			var l32 uint32
			if err := binary.Read(br, binary.BigEndian, &l32); err != nil {
				return err
			}
			l = uint64(l32)
		}
		_, err := io.CopyN(io.Discard, br, int64(l))
		return err
	}
	if err := skip(4); err != nil {
		return nil, err
	}
	if err := skip(4); err != nil {
		return nil, err
	}
	layerLen := 4
	if psb {
		layerLen = 8
	}
	if err := skip(layerLen); err != nil {
		return nil, err
	}

	var comp uint16
	if err := binary.Read(br, binary.BigEndian, &comp); err != nil {
		return nil, err
	}
	bps := int(hdr.Depth) / 8
	rowBytes := w * bps
	planes := make([][]byte, n)
	switch comp {
	case 0: // raw
		for c := range planes {
			planes[c] = make([]byte, rowBytes*h)
			if _, err := io.ReadFull(br, planes[c]); err != nil {
				return nil, err
			}
		}
	case 1: // PackBits RLE: row byte counts first, then rows
		counts := make([]int, n*h)
		for i := range counts {
			if psb {
				var c uint32
				if err := binary.Read(br, binary.BigEndian, &c); err != nil {
					return nil, err
				}
				counts[i] = int(c)
			} else {
				var c uint16
				if err := binary.Read(br, binary.BigEndian, &c); err != nil {
					return nil, err
				}
				counts[i] = int(c)
			}
		}
		for c := range planes {
			planes[c] = make([]byte, rowBytes*h)
			for y := 0; y < h; y++ {
				src := make([]byte, counts[c*h+y])
				if _, err := io.ReadFull(br, src); err != nil {
					return nil, err
				}
				if err := unpackBits(src, planes[c][y*rowBytes:(y+1)*rowBytes]); err != nil {
					return nil, err
				}
			}
		}
	default:
		return nil, errors.New("this PSD uses ZIP compression, which isn't supported; re-save it with Maximize Compatibility")
	}

	at := func(c, i int) float64 { // channel value 0..1 at pixel i
		p := planes[c]
		if bps == 2 {
			return float64(binary.BigEndian.Uint16(p[i*2:])) / 65535
		}
		return float64(p[i]) / 255
	}
	color := 3
	if hdr.Mode == modeGray {
		color = 1
	} else if hdr.Mode == modeCMYK {
		color = 4
	}
	hasAlpha := n > color
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < w*h; i++ {
		var r, g, b float64
		switch hdr.Mode {
		case modeGray:
			r = at(0, i)
			g, b = r, r
		case modeRGB:
			r, g, b = at(0, i), at(1, i), at(2, i)
		case modeCMYK: // stored inverted (0 = full ink); simple conversion
			k := at(3, i)
			r, g, b = at(0, i)*k, at(1, i)*k, at(2, i)*k
		}
		a := 1.0
		if hasAlpha {
			a = at(color, i)
		}
		o := out.Pix[i*4:]
		o[0], o[1], o[2], o[3] = uint8(r*255+0.5), uint8(g*255+0.5), uint8(b*255+0.5), uint8(a*255+0.5)
	}
	return out, nil
}

// unpackBits decodes Apple PackBits into dst.
func unpackBits(src, dst []byte) error {
	o := 0
	for i := 0; i < len(src) && o < len(dst); {
		n := int(int8(src[i]))
		i++
		switch {
		case n >= 0:
			cnt := n + 1
			if i+cnt > len(src) || o+cnt > len(dst) {
				return errors.New("corrupt PSD data")
			}
			copy(dst[o:], src[i:i+cnt])
			i, o = i+cnt, o+cnt
		case n > -128:
			cnt := 1 - n
			if i >= len(src) || o+cnt > len(dst) {
				return errors.New("corrupt PSD data")
			}
			for k := 0; k < cnt; k++ {
				dst[o+k] = src[i]
			}
			i, o = i+1, o+cnt
		}
	}
	return nil
}
