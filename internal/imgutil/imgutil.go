// Package imgutil holds small pixel helpers shared across packages.
package imgutil

import (
	"image"
	"image/draw"
	"runtime"
	"sync"

	xdraw "golang.org/x/image/draw"
)

// ToNRGBA converts any image to a zero-origin *image.NRGBA. If img already
// is one, it is returned as-is (not copied).
func ToNRGBA(img image.Image) *image.NRGBA {
	if n, ok := img.(*image.NRGBA); ok && n.Rect.Min == (image.Point{}) {
		return n
	}
	b := img.Bounds()
	out := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(out, out.Rect, img, b.Min, draw.Src)
	return out
}

// Clone deep-copies an NRGBA image.
func Clone(img *image.NRGBA) *image.NRGBA {
	out := &image.NRGBA{Pix: make([]uint8, len(img.Pix)), Stride: img.Stride, Rect: img.Rect}
	copy(out.Pix, img.Pix)
	return out
}

// ParallelRows calls fn for row ranges [y0,y1) split across CPUs.
func ParallelRows(height int, fn func(y0, y1 int)) {
	workers := runtime.GOMAXPROCS(0)
	if workers > height {
		workers = height
	}
	if workers <= 1 || height < 64 {
		fn(0, height)
		return
	}
	chunk := (height + workers - 1) / workers
	var wg sync.WaitGroup
	for y := 0; y < height; y += chunk {
		y0, y1 := y, min(y+chunk, height)
		wg.Add(1)
		go func() { defer wg.Done(); fn(y0, y1) }()
	}
	wg.Wait()
}

// Fit downscales img so its long edge is at most maxEdge (never upscales).
func Fit(img *image.NRGBA, maxEdge int) *image.NRGBA {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	if w <= maxEdge && h <= maxEdge {
		return img
	}
	scale := float64(maxEdge) / float64(max(w, h))
	nw, nh := max(1, int(float64(w)*scale+0.5)), max(1, int(float64(h)*scale+0.5))
	out := image.NewNRGBA(image.Rect(0, 0, nw, nh))
	xdraw.CatmullRom.Scale(out, out.Rect, img, img.Rect, xdraw.Src, nil)
	return out
}

// Orient applies an EXIF orientation (1-8) to img.
func Orient(img *image.NRGBA, o int) *image.NRGBA {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	dw, dh := w, h
	if o >= 5 {
		dw, dh = h, w
	}
	out := image.NewNRGBA(image.Rect(0, 0, dw, dh))
	ParallelRows(dh, func(y0, y1 int) {
		for y := y0; y < y1; y++ {
			for x := 0; x < dw; x++ {
				var sx, sy int
				switch o {
				case 2:
					sx, sy = w-1-x, y
				case 3:
					sx, sy = w-1-x, h-1-y
				case 4:
					sx, sy = x, h-1-y
				case 5:
					sx, sy = y, x
				case 6:
					sx, sy = y, h-1-x
				case 7:
					sx, sy = w-1-y, h-1-x
				case 8:
					sx, sy = w-1-y, x
				default:
					sx, sy = x, y
				}
				si := sy*img.Stride + sx*4
				di := y*out.Stride + x*4
				copy(out.Pix[di:di+4], img.Pix[si:si+4])
			}
		}
	})
	return out
}
