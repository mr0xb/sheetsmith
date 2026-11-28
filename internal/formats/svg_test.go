package formats

import (
	"bytes"
	"compress/gzip"
	"context"
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFile(t *testing.T, name string, data []byte) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func px(img *image.NRGBA, x, y int) []uint8 {
	i := y*img.Stride + x*4
	return img.Pix[i : i+4]
}

// A top-level <style> (outside <defs>) must still apply: oksvg only reads
// styles inside <defs>, and the decoder relocates them.
const styledSVG = `<?xml version="1.0"?>
<svg xmlns="http://www.w3.org/2000/svg" width="2in" height="1in" viewBox="0 0 100 50">
  <style>.red{fill:#ff0000}</style>
  <rect class="red" x="0" y="0" width="50" height="50"/>
</svg>`

func TestSVGDecode(t *testing.T) {
	img, err := Load(context.Background(), writeFile(t, "a.svg", []byte(styledSVG)), DefaultOptions)
	if err != nil {
		t.Fatal(err)
	}
	n := img.(*image.NRGBA)
	if b := n.Bounds(); b.Dx() != 2*b.Dy() || b.Dx() < svgMinEdge {
		t.Fatalf("size %v: want 2:1 aspect with long edge >= %d", b, svgMinEdge)
	}
	h := n.Bounds().Dy()
	if p := px(n, h/2, h/2); p[0] != 255 || p[1] != 0 || p[3] != 255 {
		t.Fatalf("left half should be opaque red from the CSS class, got %v", p)
	}
	if p := px(n, h+h/2, h/2); p[3] != 0 {
		t.Fatalf("right half should be transparent, got %v", p)
	}
}

func TestSVGZ(t *testing.T) {
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	zw.Write([]byte(styledSVG))
	zw.Close()
	if _, err := Load(context.Background(), writeFile(t, "a.svgz", buf.Bytes()), DefaultOptions); err != nil {
		t.Fatal(err)
	}
}

func TestSVGWarnings(t *testing.T) {
	cases := []struct {
		name, body string
		want       string // substring of warning, "" = no warning
	}{
		{"plain", `<circle cx="50" cy="25" r="20" fill="blue"/>`, ""},
		{"text", `<circle cx="50" cy="25" r="20"/><text x="10" y="20">Hi</text>`, "text"},
		{"unused clip", `<defs><clipPath id="c"><rect width="5" height="5"/></clipPath></defs><circle cx="5" cy="5" r="4"/>`, ""},
		{"used clip", `<defs><clipPath id="c"><rect width="5" height="5"/></clipPath></defs><circle clip-path="url(#c)" cx="5" cy="5" r="4"/>`, "clipping"},
		{"style filter", `<circle style="filter:url(#f)" cx="5" cy="5" r="4"/>`, "filters"},
		{"pattern", `<defs><pattern id="p" width="2" height="2"/></defs><rect fill="url(#p)" width="9" height="9"/>`, "pattern"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			doc := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 50">` + c.body + `</svg>`
			img, err := Load(context.Background(), writeFile(t, "x.svg", []byte(doc)), DefaultOptions)
			if img == nil {
				t.Fatalf("no image: %v", err)
			}
			w, isWarn := AsWarning(err)
			switch {
			case c.want == "" && err != nil:
				t.Fatalf("unexpected error %v", err)
			case c.want != "" && (!isWarn || !strings.Contains(w.Message, c.want)):
				t.Fatalf("want warning containing %q, got %v", c.want, err)
			}
		})
	}
}

func TestSVGInvalid(t *testing.T) {
	_, err := Load(context.Background(), writeFile(t, "bad.svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg"><rect/></svg>`)), DefaultOptions)
	if err == nil {
		t.Fatal("expected error for SVG without size")
	}
}

func TestCSSLength(t *testing.T) {
	for in, want := range map[string]float64{"96": 96, "96px": 96, "1in": 96, "72pt": 96, "25.4mm": 96, "2.54cm": 96, "100%": 0, "": 0} {
		if got := cssLength(in); got < want-0.001 || got > want+0.001 {
			t.Errorf("cssLength(%q) = %v, want %v", in, got, want)
		}
	}
}

// Both gradient unit systems must span the shape at any render size
// (userSpaceOnUse needed the vendored oksvg patch, see third_party/oksvg).
func TestSVGGradients(t *testing.T) {
	stops := `<stop offset="0" stop-color="#ff0000"/><stop offset="1" stop-color="#0000ff"/>`
	for name, grad := range map[string]string{
		"userSpace":   `<linearGradient id="g" x1="0" y1="0" x2="200" y2="0" gradientUnits="userSpaceOnUse">` + stops + `</linearGradient>`,
		"boundingBox": `<linearGradient id="g">` + stops + `</linearGradient>`,
		"radialUser":  `<radialGradient id="g" cx="100" cy="50" r="100" gradientUnits="userSpaceOnUse">` + stops + `</radialGradient>`,
	} {
		t.Run(name, func(t *testing.T) {
			svg := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 200 100"><defs>` + grad +
				`</defs><g transform="translate(0,0)"><rect width="200" height="100" style="fill:url(#g)"/></g></svg>`
			img, err := Load(context.Background(), writeFile(t, "g.svg", []byte(svg)), DefaultOptions)
			if err != nil {
				t.Fatal(err)
			}
			n := img.(*image.NRGBA)
			w := n.Bounds().Dx()
			var probe [2][]uint8
			if name == "radialUser" {
				probe = [2][]uint8{px(n, w/2, n.Bounds().Dy()/2), px(n, w/50, n.Bounds().Dy()/2)} // center vs near edge
			} else {
				probe = [2][]uint8{px(n, w/20, 50), px(n, w*19/20, 50)} // left vs right
			}
			if !(probe[0][0] > 200 && probe[0][2] < 60 && probe[1][2] > 160) {
				t.Fatalf("gradient not spread across shape: first=%v second=%v", probe[0], probe[1])
			}
		})
	}
}
