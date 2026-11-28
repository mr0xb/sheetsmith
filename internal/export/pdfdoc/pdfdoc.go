// Package pdfdoc is a minimal PDF 1.4 writer: pages, RGB images with
// optional alpha (soft mask), stroked and filled vector paths, and text in
// the standard Helvetica fonts. It is all Sheetsmith needs for print sheets
// and test pages, with no external dependencies.
package pdfdoc

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"image"
	"image/jpeg"
	"io"
)

// Doc accumulates PDF objects.
type Doc struct {
	objs   []*bytes.Buffer // index i is object number i+1
	pages  []int
	iccObj int          // sRGB ICC profile stream, if UseSRGB was called
	fonts  map[Font]int // font objects, added on first use
}

// New creates a document. Objects 1 and 2 are reserved for catalog and page tree.
func New() *Doc {
	d := &Doc{}
	d.reserve() // 1: catalog
	d.reserve() // 2: pages
	return d
}

func (d *Doc) reserve() int {
	d.objs = append(d.objs, &bytes.Buffer{})
	return len(d.objs)
}

func (d *Doc) set(n int, format string, a ...any) {
	d.objs[n-1].Reset()
	fmt.Fprintf(d.objs[n-1], format, a...)
}

func (d *Doc) addStream(dict string, data []byte) int {
	n := d.reserve()
	b := d.objs[n-1]
	fmt.Fprintf(b, "<< %s /Length %d >>\nstream\n", dict, len(data))
	b.Write(data)
	b.WriteString("\nendstream")
	return n
}

// Encoding for image color data.
type Encoding int

const (
	Lossless Encoding = iota // Flate (zlib)
	JPEG                     // DCT, smaller files
)

// Image is a placed-image handle.
type Image struct{ obj int }

// AddImage embeds an image. Alpha, if any, becomes a lossless soft mask.
func (d *Doc) AddImage(img *image.NRGBA, enc Encoding, jpegQuality int) (Image, error) {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	rgb := make([]byte, 0, w*h*3)
	alpha := make([]byte, 0, w*h)
	opaque := true
	for y := 0; y < h; y++ {
		row := img.Pix[y*img.Stride : y*img.Stride+w*4]
		for i := 0; i < len(row); i += 4 {
			rgb = append(rgb, row[i], row[i+1], row[i+2])
			alpha = append(alpha, row[i+3])
			if row[i+3] != 255 {
				opaque = false
			}
		}
	}

	smask := ""
	if !opaque {
		z, err := deflate(alpha)
		if err != nil {
			return Image{}, err
		}
		n := d.addStream(fmt.Sprintf("/Type /XObject /Subtype /Image /Width %d /Height %d /ColorSpace /DeviceGray /BitsPerComponent 8 /Filter /FlateDecode", w, h), z)
		smask = fmt.Sprintf(" /SMask %d 0 R", n)
	}

	var data []byte
	filter := "/FlateDecode"
	if enc == JPEG {
		var buf bytes.Buffer
		if err := jpeg.Encode(&buf, &rgbImage{rgb: rgb, w: w, h: h}, &jpeg.Options{Quality: jpegQuality}); err != nil {
			return Image{}, err
		}
		data, filter = buf.Bytes(), "/DCTDecode"
	} else {
		z, err := deflate(rgb)
		if err != nil {
			return Image{}, err
		}
		data = z
	}
	cs := "/DeviceRGB"
	if d.iccObj != 0 {
		cs = fmt.Sprintf("[/ICCBased %d 0 R]", d.iccObj)
	}
	n := d.addStream(fmt.Sprintf("/Type /XObject /Subtype /Image /Width %d /Height %d /ColorSpace %s /BitsPerComponent 8 /Filter %s%s", w, h, cs, filter, smask), data)
	return Image{obj: n}, nil
}

// Page is a page being drawn. Coordinates are in points from the TOP-left,
// like the rest of the app; Page converts to PDF's bottom-left origin.
type Page struct {
	doc    *Doc
	w, h   float64
	ops    bytes.Buffer
	images map[int]string
	fonts  map[int]string // font object -> resource name
}

// AddPage starts a new page of the given size in points.
func (d *Doc) AddPage(w, h float64) *Page {
	return &Page{doc: d, w: w, h: h, images: map[int]string{}}
}

// FillRect paints a solid rectangle.
func (p *Page) FillRect(x, y, w, h float64, r, g, b uint8) {
	fmt.Fprintf(&p.ops, "q %s rg %s %s %s %s re f Q\n", rgb(r, g, b), num(x), num(p.h-y-h), num(w), num(h))
}

// DrawImage places an image to fill the given rectangle.
func (p *Page) DrawImage(img Image, x, y, w, h float64) {
	name, ok := p.images[img.obj]
	if !ok {
		name = fmt.Sprintf("Im%d", len(p.images))
		p.images[img.obj] = name
	}
	fmt.Fprintf(&p.ops, "q %s 0 0 %s %s %s cm /%s Do Q\n", num(w), num(h), num(x), num(p.h-y-h), name)
}

// Path builds a vector path in top-left coordinates.
type Path struct {
	p   *Page
	ops bytes.Buffer
}

// BeginPath starts a new path.
func (p *Page) BeginPath() *Path { return &Path{p: p} }

func (pa *Path) MoveTo(x, y float64) *Path {
	fmt.Fprintf(&pa.ops, "%s %s m ", num(x), num(pa.p.h-y))
	return pa
}
func (pa *Path) LineTo(x, y float64) *Path {
	fmt.Fprintf(&pa.ops, "%s %s l ", num(x), num(pa.p.h-y))
	return pa
}
func (pa *Path) CurveTo(x1, y1, x2, y2, x3, y3 float64) *Path {
	h := pa.p.h
	fmt.Fprintf(&pa.ops, "%s %s %s %s %s %s c ", num(x1), num(h-y1), num(x2), num(h-y2), num(x3), num(h-y3))
	return pa
}
func (pa *Path) Close() *Path { pa.ops.WriteString("h "); return pa }

// Stroke draws the path outline. dash may be nil for a solid line.
func (pa *Path) Stroke(width float64, r, g, b uint8, dash []float64) {
	d := ""
	if len(dash) > 0 {
		d = "["
		for _, v := range dash {
			d += num(v) + " "
		}
		d += "] 0 d "
	}
	fmt.Fprintf(&pa.p.ops, "q %s RG %s w %s%sS Q\n", rgb(r, g, b), num(width), d, pa.ops.String())
}

// Fill paints the inside of the path (nonzero winding rule).
func (pa *Path) Fill(r, g, b uint8) {
	fmt.Fprintf(&pa.p.ops, "q %s rg %sf Q\n", rgb(r, g, b), pa.ops.String())
}

// Circle adds a closed circle (four Bézier arcs) to the path.
func (pa *Path) Circle(cx, cy, radius float64) *Path {
	const k = 0.5522847498 // control point distance for a quarter circle
	c := radius * k
	pa.MoveTo(cx+radius, cy)
	pa.CurveTo(cx+radius, cy+c, cx+c, cy+radius, cx, cy+radius)
	pa.CurveTo(cx-c, cy+radius, cx-radius, cy+c, cx-radius, cy)
	pa.CurveTo(cx-radius, cy-c, cx-c, cy-radius, cx, cy-radius)
	pa.CurveTo(cx+c, cy-radius, cx+radius, cy-c, cx+radius, cy)
	return pa.Close()
}

// Finish adds the page to the document.
func (p *Page) Finish() {
	d := p.doc
	content := d.addStream("", p.ops.Bytes())
	res := ""
	for obj, name := range p.images {
		res += fmt.Sprintf("/%s %d 0 R ", name, obj)
	}
	fonts := ""
	if len(p.fonts) > 0 {
		fonts = "/Font << "
		for obj, name := range p.fonts {
			fonts += fmt.Sprintf("/%s %d 0 R ", name, obj)
		}
		fonts += ">> "
	}
	n := d.reserve()
	d.set(n, "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %s %s] /Resources << /XObject << %s>> %s>> /Contents %d 0 R >>",
		num(p.w), num(p.h), res, fonts, content)
	d.pages = append(d.pages, n)
}

// WriteTo serializes the document.
func (d *Doc) WriteTo(w io.Writer) (int64, error) {
	intent := ""
	if d.iccObj != 0 {
		intent = fmt.Sprintf(" /OutputIntents [<< /Type /OutputIntent /S /GTS_PDFX /OutputConditionIdentifier (sRGB IEC61966-2.1) /RegistryName (http://www.color.org) /DestOutputProfile %d 0 R >>]", d.iccObj)
	}
	d.set(1, "<< /Type /Catalog /Pages 2 0 R%s >>", intent)
	kids := ""
	for _, n := range d.pages {
		kids += fmt.Sprintf("%d 0 R ", n)
	}
	d.set(2, "<< /Type /Pages /Kids [%s] /Count %d >>", kids, len(d.pages))

	var out bytes.Buffer
	out.WriteString("%PDF-1.4\n%\xe2\xe3\xcf\xd3\n")
	offsets := make([]int, len(d.objs))
	for i, o := range d.objs {
		offsets[i] = out.Len()
		fmt.Fprintf(&out, "%d 0 obj\n", i+1)
		out.Write(o.Bytes())
		out.WriteString("\nendobj\n")
	}
	xref := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n0000000000 65535 f \n", len(d.objs)+1)
	for _, off := range offsets {
		fmt.Fprintf(&out, "%010d 00000 n \n", off)
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root 1 0 R /Info << /Producer (Sheetsmith) >> >>\nstartxref\n%d\n%%%%EOF\n", len(d.objs)+1, xref)
	return out.WriteTo(w)
}

func deflate(b []byte) ([]byte, error) {
	var buf bytes.Buffer
	zw, _ := zlib.NewWriterLevel(&buf, zlib.DefaultCompression)
	if _, err := zw.Write(b); err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func num(f float64) string {
	s := fmt.Sprintf("%.3f", f)
	s = trimZeros(s)
	return s
}

func trimZeros(s string) string {
	for len(s) > 1 && s[len(s)-1] == '0' {
		s = s[:len(s)-1]
	}
	if s[len(s)-1] == '.' {
		s = s[:len(s)-1]
	}
	if s == "-0" {
		return "0"
	}
	return s
}

func rgb(r, g, b uint8) string {
	return fmt.Sprintf("%s %s %s", num(float64(r)/255), num(float64(g)/255), num(float64(b)/255))
}
