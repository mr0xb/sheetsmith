package render

import (
	"image"
	"testing"

	"sheetsmith/internal/layout"
	"sheetsmith/internal/params"
)

func solidRGBA(w, h int, r, g, b uint8) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = r, g, b, 255
	}
	return img
}

func at(img *image.NRGBA, x, y int) [4]uint8 {
	i := y*img.Stride + x*4
	return [4]uint8{img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3]}
}

func TestBorder(t *testing.T) {
	src := solidRGBA(100, 100, 0, 255, 0) // green
	border := params.Values{"border": true, "borderColor": "#ff0000", "borderWidth": 4.0}
	for _, shape := range []layout.Shape{layout.ShapeRect, layout.ShapeRounded, layout.ShapeEllipse} {
		t.Run(string(shape), func(t *testing.T) {
			cell := layout.Cell{Rect: layout.Rect{W: 100, H: 100}, Shape: shape, Radius: 20}
			img := RenderCell(Request{Source: src, Cell: cell, PxPerPt: 1, Transform: border})
			// Just inside the left edge, at mid-height: border color.
			if p := at(img, 2, 50); p != [4]uint8{255, 0, 0, 255} {
				t.Errorf("edge pixel = %v, want opaque red", p)
			}
			// Center: untouched sticker.
			if p := at(img, 50, 50); p != [4]uint8{0, 255, 0, 255} {
				t.Errorf("center pixel = %v, want green", p)
			}
			// Just inside the border band: sticker again.
			if p := at(img, 7, 50); p[1] != 255 || p[0] != 0 {
				t.Errorf("pixel past the border = %v, want green", p)
			}
			// Corner outside rounded/ellipse shapes stays transparent.
			if shape != layout.ShapeRect {
				if p := at(img, 0, 0); p[3] != 0 {
					t.Errorf("corner pixel = %v, want transparent", p)
				}
			}
		})
	}

	// Off by default; border scales with resolution (4pt at 2px/pt = 8px).
	cell := layout.Cell{Rect: layout.Rect{W: 100, H: 100}, Shape: layout.ShapeRect}
	if p := at(RenderCell(Request{Source: src, Cell: cell, PxPerPt: 1}), 1, 50); p[0] != 0 {
		t.Errorf("border drawn while disabled: %v", p)
	}
	img := RenderCell(Request{Source: src, Cell: cell, PxPerPt: 2, Transform: border})
	if p := at(img, 6, 100); p[0] != 255 {
		t.Errorf("border should be 8px wide at 2px/pt, pixel 6 = %v", p)
	}
	if p := at(img, 9, 100); p[0] != 0 {
		t.Errorf("border too wide at 2px/pt, pixel 9 = %v", p)
	}
}

func TestBleedAndHexagon(t *testing.T) {
	src := solidRGBA(100, 100, 0, 0, 255)
	// 100×100 pt cell with 10 pt bleed at 1 px/pt → 120×120 image.
	cell := layout.Cell{Rect: layout.Rect{X: 50, Y: 50, W: 100, H: 100}, Shape: layout.ShapeRect, Bleed: 10}
	img := RenderCell(Request{Source: src, Cell: cell, PxPerPt: 1,
		Transform: params.Values{"border": true, "borderColor": "#ff0000", "borderWidth": 4.0}})
	if b := img.Bounds(); b.Dx() != 120 || b.Dy() != 120 {
		t.Fatalf("bleed image size %v, want 120×120", b)
	}
	if p := at(img, 2, 60); p[3] != 255 || p[0] != 255 {
		t.Errorf("bleed area should carry the border color, got %v", p)
	}
	if p := at(img, 12, 60); p[0] != 255 {
		t.Errorf("just inside the cut line should be border, got %v", p)
	}
	if p := at(img, 20, 60); p[2] != 255 || p[0] != 0 {
		t.Errorf("inside the border should be the image, got %v", p)
	}

	hex := layout.Cell{Rect: layout.Rect{W: 100, H: 115.47}, Shape: layout.ShapeHexagon}
	hex.Points = hex.Polygon()
	img = RenderCell(Request{Source: src, Cell: hex, PxPerPt: 1})
	if p := at(img, 50, 57); p[3] != 255 {
		t.Errorf("hexagon center should be opaque, got %v", p)
	}
	if p := at(img, 2, 2); p[3] != 0 {
		t.Errorf("hexagon corner should be transparent, got %v", p)
	}
	if p := at(img, 2, 57); p[3] != 255 {
		t.Errorf("hexagon side edge (pointy-top) should be opaque, got %v", p)
	}
}
