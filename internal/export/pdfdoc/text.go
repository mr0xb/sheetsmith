package pdfdoc

import (
	"fmt"
	"strings"
)

// Font is one of the PDF standard fonts, which every viewer and printer
// has built in, so nothing is embedded. Text is WinAnsi-encoded: ASCII plus
// the few typographic characters in winAnsi below.
type Font int

const (
	Helvetica Font = iota
	HelveticaBold
)

var fontNames = [...]string{Helvetica: "Helvetica", HelveticaBold: "Helvetica-Bold"}

// Glyph widths (1/1000 em) for ASCII 32..126, from Adobe's Core 14 AFM files.
var widths = [...][95]int{
	Helvetica: {
		278, 278, 355, 556, 556, 889, 667, 191, 333, 333, 389, 584, 278, 333, 278, 278, // space../
		556, 556, 556, 556, 556, 556, 556, 556, 556, 556, // 0..9
		278, 278, 584, 584, 584, 556, 1015, // :..@
		667, 667, 722, 722, 667, 611, 778, 722, 278, 500, 667, 556, 833, // A..M
		722, 778, 667, 778, 722, 667, 611, 722, 667, 944, 667, 667, 611, // N..Z
		278, 278, 278, 469, 556, 333, // [..`
		556, 556, 500, 556, 556, 278, 556, 556, 222, 222, 500, 222, 833, // a..m
		556, 556, 556, 556, 333, 500, 278, 556, 500, 722, 500, 500, 500, // n..z
		334, 260, 334, 584, // {..~
	},
	HelveticaBold: {
		278, 333, 474, 556, 556, 889, 722, 238, 333, 333, 389, 584, 278, 333, 278, 278,
		556, 556, 556, 556, 556, 556, 556, 556, 556, 556,
		333, 333, 584, 584, 584, 611, 975,
		722, 722, 722, 722, 667, 611, 778, 722, 278, 556, 722, 611, 833,
		722, 778, 667, 778, 722, 667, 611, 722, 667, 944, 667, 667, 611,
		333, 278, 333, 584, 556, 333,
		556, 611, 556, 611, 556, 333, 611, 611, 278, 278, 556, 278, 889,
		611, 611, 611, 611, 389, 556, 333, 611, 556, 778, 556, 556, 500,
		389, 280, 389, 584,
	},
}

// winAnsi maps the non-ASCII characters we use to their WinAnsiEncoding
// byte and width (the same in both fonts).
var winAnsi = map[rune]struct {
	b byte
	w int
}{
	'–': {0x96, 556}, '—': {0x97, 1000}, '•': {0x95, 350}, '…': {0x85, 1000},
	'‘': {0x91, 222}, '’': {0x92, 222}, '“': {0x93, 333}, '”': {0x94, 333},
	'‹': {0x8B, 333}, '›': {0x9B, 333}, '×': {0xD7, 584}, '±': {0xB1, 584}, '°': {0xB0, 400}, '½': {0xBD, 834}, '¼': {0xBC, 834}, '¾': {0xBE, 834},
	'→': {'>', 584}, '←': {'<', 584}, // not in WinAnsi; shown as > and <
}

// encode converts s to WinAnsi bytes; unsupported characters become '?'.
func encode(s string) []byte {
	out := make([]byte, 0, len(s))
	for _, r := range s {
		switch {
		case r >= 32 && r <= 126:
			out = append(out, byte(r))
		case winAnsi[r].b != 0:
			out = append(out, winAnsi[r].b)
		default:
			out = append(out, '?')
		}
	}
	return out
}

// TextWidth returns the advance width of s in points.
func TextWidth(f Font, size float64, s string) float64 {
	w := 0
	for _, r := range s {
		switch {
		case r >= 32 && r <= 126:
			w += widths[f][r-32]
		case winAnsi[r].b != 0:
			w += winAnsi[r].w
		default:
			w += widths[f]['?'-32]
		}
	}
	return float64(w) * size / 1000
}

// Wrap breaks s into lines no wider than maxW points, at spaces.
func Wrap(f Font, size, maxW float64, s string) []string {
	var lines []string
	for _, para := range strings.Split(s, "\n") {
		line := ""
		for _, word := range strings.Fields(para) {
			if line != "" && TextWidth(f, size, line+" "+word) > maxW {
				lines = append(lines, line)
				line = word
			} else if line == "" {
				line = word
			} else {
				line += " " + word
			}
		}
		lines = append(lines, line)
	}
	return lines
}

// Align is the horizontal anchor of a line of text.
type Align int

const (
	Left Align = iota
	Center
	Right
)

// Text draws one line of text. (x, y) is the anchor point on the baseline,
// in top-left page coordinates; align says which end of the line (or its
// middle) sits there. vertical rotates the line 90° to read bottom to top,
// with the anchor still measured along the line.
func (p *Page) Text(x, y float64, f Font, size float64, align Align, vertical bool, r, g, b uint8, s string) {
	w := TextWidth(f, size, s)
	shift := 0.0
	switch align {
	case Center:
		shift = w / 2
	case Right:
		shift = w
	}
	name := p.font(f)
	py := p.h - y
	var tm string
	if vertical {
		tm = fmt.Sprintf("0 1 -1 0 %s %s", num(x), num(py-shift)) // up the page
	} else {
		tm = fmt.Sprintf("1 0 0 1 %s %s", num(x-shift), num(py))
	}
	fmt.Fprintf(&p.ops, "q %s rg BT /%s %s Tf %s Tm (%s) Tj ET Q\n", rgb(r, g, b), name, num(size), tm, escape(encode(s)))
}

func escape(b []byte) string {
	var sb strings.Builder
	for _, c := range b {
		switch c {
		case '(', ')', '\\':
			sb.WriteByte('\\')
			sb.WriteByte(c)
		default:
			if c >= 0x80 {
				fmt.Fprintf(&sb, "\\%03o", c)
			} else {
				sb.WriteByte(c)
			}
		}
	}
	return sb.String()
}

// font returns the page's resource name for f, adding the font to the
// document the first time it is used.
func (p *Page) font(f Font) string {
	d := p.doc
	if d.fonts == nil {
		d.fonts = map[Font]int{}
	}
	obj, ok := d.fonts[f]
	if !ok {
		obj = d.reserve()
		d.set(obj, "<< /Type /Font /Subtype /Type1 /BaseFont /%s /Encoding /WinAnsiEncoding >>", fontNames[f])
		d.fonts[f] = obj
	}
	if p.fonts == nil {
		p.fonts = map[int]string{}
	}
	name, ok := p.fonts[obj]
	if !ok {
		name = fmt.Sprintf("F%d", len(p.fonts)+1)
		p.fonts[obj] = name
	}
	return name
}
