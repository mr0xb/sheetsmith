package formats

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"image"
	"io"
	"math"
	"os"
	"sort"
	"strconv"
	"strings"

	"github.com/fyne-io/oksvg"
	"github.com/srwiley/rasterx"

	"sheetsmith/internal/imgutil"
)

// svgDecoder rasterizes SVG/SVGZ with oksvg (pure Go, BSD-3). It covers
// shapes, paths, gradients, transforms, <use> and CSS classes, which is what
// design tools emit for most stickers and logos. Elements it can't draw
// (text, clip paths, masks, filters, embedded images) are reported as a
// Warning so the UI can tell the user, rather than failing silently.
type svgDecoder struct{}

func init() { Register(110, svgDecoder{}) }

func (svgDecoder) Info() Info {
	return Info{ID: "svg", Name: "SVG", Extensions: []string{"svg", "svgz"}, Vector: true}
}

// Elements oksvg can't draw, by the name shown to the user.
var (
	// Drawn wherever they appear (outside <defs>).
	svgUnsupportedDrawn = map[string]string{
		"text": "text", "tspan": "text", "textPath": "text",
		"image": "embedded images", "foreignObject": "HTML content", "symbol": "symbols",
	}
	// Only matter when something references them.
	svgUnsupportedRefs = map[string]string{
		"clip-path": "clipping paths", "mask": "masks", "filter": "filters (blur, shadow…)",
		"marker-start": "line markers", "marker-mid": "line markers", "marker-end": "line markers",
	}
)

// svgMinEdge makes small icons (e.g. a 24×24 viewBox) rasterize crisply.
const svgMinEdge = 2400

func (svgDecoder) Decode(_ context.Context, path string, opt Options) (image.Image, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if bytes.HasPrefix(data, []byte{0x1f, 0x8b}) { // .svgz
		zr, err := gzip.NewReader(bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		if data, err = io.ReadAll(io.LimitReader(zr, 64<<20)); err != nil {
			return nil, err
		}
	}

	info, err := scanSVG(data)
	if err != nil {
		return nil, fmt.Errorf("invalid SVG: %w", err)
	}
	icon, err := oksvg.ReadIconStream(bytes.NewReader(info.fixed), oksvg.IgnoreErrorMode)
	if err != nil {
		return nil, fmt.Errorf("invalid SVG: %w", err)
	}

	// Drawing area in SVG user units.
	vw, vh := icon.ViewBox.W, icon.ViewBox.H
	if vw <= 0 || vh <= 0 {
		vw, vh = info.widthPx, info.heightPx
		icon.ViewBox.W, icon.ViewBox.H = vw, vh
	}
	if vw <= 0 || vh <= 0 {
		return nil, errors.New("SVG has no size (needs a viewBox or width/height)")
	}
	// Physical size in CSS pixels (96/in); fall back to the viewBox.
	pw, ph := info.widthPx, info.heightPx
	if pw <= 0 || ph <= 0 {
		pw, ph = vw, vh
	}

	dpi := opt.DPI
	if dpi <= 0 {
		dpi = DefaultOptions.DPI
	}
	long := math.Max(pw, ph) * dpi / 96
	long = math.Max(long, svgMinEdge)
	if opt.MaxPixels > 0 {
		long = math.Min(long, float64(opt.MaxPixels))
	}
	scale := long / math.Max(vw, vh)
	w, h := max(1, int(math.Round(vw*scale))), max(1, int(math.Round(vh*scale)))

	icon.SetTarget(0, 0, float64(w), float64(h))
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	scanner := rasterx.NewScannerGV(w, h, dst, dst.Bounds())
	icon.Draw(rasterx.NewDasher(w, h, scanner), 1)
	img := imgutil.ToNRGBA(dst)

	if len(info.unsupported) > 0 {
		msg := "Not shown: " + strings.Join(info.unsupported, ", ") + "."
		if strings.Contains(msg, "text") {
			msg += " Convert text to outlines in your design app (Illustrator: Type › Create Outlines; Inkscape: Path › Object to Path)."
		}
		return img, &Warning{Message: msg}
	}
	return img, nil
}

type svgInfo struct {
	widthPx, heightPx float64  // root width/height in CSS px (0 if absent or %)
	unsupported       []string // friendly names, sorted, unique
	fixed             []byte   // document with top-level <style> moved into <defs>
}

// scanSVG reads the document once to find its physical size and any
// elements the renderer will skip. oksvg only applies <style> blocks inside
// <defs>, so stray top-level ones are wrapped in <defs> here.
func scanSVG(data []byte) (svgInfo, error) {
	var info svgInfo
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = false
	seen := map[string]bool{}
	patterns := map[string]bool{}
	var fillRefs []string
	depthDefs := 0
	type span struct{ start, end int64 }
	var looseStyles []span
	var styleStart int64 = -1
	root := true
	for {
		before := dec.InputOffset()
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return info, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			name := t.Name.Local
			if root && name == "svg" {
				root = false
				for _, a := range t.Attr {
					switch a.Name.Local {
					case "width":
						info.widthPx = cssLength(a.Value)
					case "height":
						info.heightPx = cssLength(a.Value)
					}
				}
			}
			if name == "defs" {
				depthDefs++
			}
			if name == "style" && depthDefs == 0 {
				styleStart = before
			}
			if friendly, ok := svgUnsupportedDrawn[name]; ok && (depthDefs == 0 || name == "symbol") {
				seen[friendly] = true
			}
			if name == "pattern" {
				for _, a := range t.Attr {
					if a.Name.Local == "id" {
						patterns[a.Value] = true
					}
				}
			}
			for _, a := range t.Attr {
				attrs := map[string]string{a.Name.Local: a.Value}
				if a.Name.Local == "style" { // style="clip-path:url(#c); fill:url(#p)"
					for _, decl := range strings.Split(a.Value, ";") {
						if k, v, ok := strings.Cut(decl, ":"); ok {
							attrs[strings.TrimSpace(k)] = strings.TrimSpace(v)
						}
					}
				}
				for k, v := range attrs {
					if friendly, ok := svgUnsupportedRefs[k]; ok && v != "" && v != "none" {
						seen[friendly] = true
					}
					if (k == "fill" || k == "stroke") && strings.HasPrefix(v, "url(") {
						fillRefs = append(fillRefs, strings.Trim(strings.TrimPrefix(v, "url("), "#)'\" "))
					}
				}
			}
		case xml.EndElement:
			if t.Name.Local == "defs" && depthDefs > 0 {
				depthDefs--
			}
			if t.Name.Local == "style" && styleStart >= 0 {
				looseStyles = append(looseStyles, span{styleStart, dec.InputOffset()})
				styleStart = -1
			}
		}
	}
	for _, id := range fillRefs {
		if patterns[id] {
			seen["pattern fills"] = true
		}
	}
	for k, v := range seen {
		if v {
			info.unsupported = append(info.unsupported, k)
		}
	}
	sort.Strings(info.unsupported)

	info.fixed = data
	if len(looseStyles) > 0 {
		var b bytes.Buffer
		last := int64(0)
		for _, s := range looseStyles {
			b.Write(data[last:s.start])
			b.WriteString("<defs>")
			b.Write(data[s.start:s.end])
			b.WriteString("</defs>")
			last = s.end
		}
		b.Write(data[last:])
		info.fixed = b.Bytes()
	}
	return info, nil
}

// cssLength converts an SVG length ("210mm", "2in", "300", "300px") to CSS
// pixels. Percentages and unknown units return 0.
func cssLength(s string) float64 {
	s = strings.TrimSpace(s)
	units := []struct {
		suffix string
		px     float64
	}{{"px", 1}, {"pt", 96.0 / 72}, {"pc", 16}, {"mm", 96 / 25.4}, {"cm", 96 / 2.54}, {"in", 96}}
	mult := 1.0
	for _, u := range units {
		if strings.HasSuffix(s, u.suffix) {
			s, mult = strings.TrimSuffix(s, u.suffix), u.px
			break
		}
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || v <= 0 {
		return 0
	}
	return v * mult
}
