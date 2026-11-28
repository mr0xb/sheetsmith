package pdfdoc

import (
	"bytes"
	"encoding/binary"
	"math"
)

// SRGBProfile builds a standard ICC v2 sRGB display profile (D50-adapted
// primaries, 1024-entry sRGB tone curves). Tagging images with it tells
// color-managed RIPs and print workflows exactly what the RGB values mean.
func SRGBProfile() []byte {
	type tag struct {
		sig  string
		data []byte
	}
	s15 := func(v float64) []byte {
		var b [4]byte
		binary.BigEndian.PutUint32(b[:], uint32(int32(math.Round(v*65536))))
		return b[:]
	}
	xyz := func(x, y, z float64) []byte {
		b := []byte("XYZ \x00\x00\x00\x00")
		b = append(b, s15(x)...)
		b = append(b, s15(y)...)
		return append(b, s15(z)...)
	}
	curve := func() []byte {
		const n = 1024
		b := []byte("curv\x00\x00\x00\x00")
		b = binary.BigEndian.AppendUint32(b, n)
		for i := 0; i < n; i++ {
			c := float64(i) / (n - 1)
			var l float64
			if c <= 0.04045 {
				l = c / 12.92
			} else {
				l = math.Pow((c+0.055)/1.055, 2.4)
			}
			b = binary.BigEndian.AppendUint16(b, uint16(math.Round(l*65535)))
		}
		return b
	}
	desc := func(s string) []byte { // textDescriptionType
		b := []byte("desc\x00\x00\x00\x00")
		b = binary.BigEndian.AppendUint32(b, uint32(len(s)+1))
		b = append(b, s...)
		b = append(b, 0)
		b = append(b, make([]byte, 4+4)...)    // unicode language + count
		b = append(b, make([]byte, 2+1+67)...) // scriptcode
		return b
	}
	text := func(s string) []byte { return append(append([]byte("text\x00\x00\x00\x00"), s...), 0) }

	trc := curve()
	tags := []tag{
		{"desc", desc("sRGB IEC61966-2.1 (Sheetsmith)")},
		{"cprt", text("No copyright, use freely")},
		{"wtpt", xyz(0.9642, 1.0, 0.8249)},
		{"rXYZ", xyz(0.4361, 0.2225, 0.0139)},
		{"gXYZ", xyz(0.3851, 0.7169, 0.0971)},
		{"bXYZ", xyz(0.1431, 0.0606, 0.7141)},
		{"rTRC", trc}, {"gTRC", trc}, {"bTRC", trc},
	}

	// Lay out: header (128) + tag count + table, then 4-byte aligned data.
	off := 128 + 4 + 12*len(tags)
	var table, data bytes.Buffer
	offsets := map[string]int{} // identical curves share one copy
	for _, t := range tags {
		key := string(t.data)
		o, ok := offsets[key]
		if !ok {
			for (off+data.Len())%4 != 0 {
				data.WriteByte(0)
			}
			o = off + data.Len()
			offsets[key] = o
			data.Write(t.data)
		}
		table.WriteString(t.sig)
		binary.Write(&table, binary.BigEndian, uint32(o))
		binary.Write(&table, binary.BigEndian, uint32(len(t.data)))
	}
	for (off+data.Len())%4 != 0 {
		data.WriteByte(0)
	}
	size := off + data.Len()

	h := make([]byte, 128)
	binary.BigEndian.PutUint32(h[0:], uint32(size))
	binary.BigEndian.PutUint32(h[8:], 0x02100000) // version 2.1
	copy(h[12:], "mntr")
	copy(h[16:], "RGB ")
	copy(h[20:], "XYZ ")
	binary.BigEndian.PutUint16(h[24:], 2026) // date
	binary.BigEndian.PutUint16(h[26:], 1)
	binary.BigEndian.PutUint16(h[28:], 1)
	copy(h[36:], "acsp")
	copy(h[68:], s15(0.9642)) // PCS illuminant D50
	copy(h[72:], s15(1.0))
	copy(h[76:], s15(0.8249))

	var out bytes.Buffer
	out.Write(h)
	binary.Write(&out, binary.BigEndian, uint32(len(tags)))
	out.Write(table.Bytes())
	out.Write(data.Bytes())
	return out.Bytes()
}

// UseSRGB tags every image added afterwards with an embedded sRGB profile
// (ICCBased color space) and declares sRGB as the document's output intent.
func (d *Doc) UseSRGB() {
	if d.iccObj != 0 {
		return
	}
	z, _ := deflate(SRGBProfile())
	d.iccObj = d.addStream("/N 3 /Alternate /DeviceRGB /Filter /FlateDecode", z)
}
