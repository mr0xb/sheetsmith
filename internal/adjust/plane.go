package adjust

import (
	"image"
	"math"

	"sheetsmith/internal/imgutil"
)

// Single-channel float helpers used by local-contrast style adjustments.

// lumaPlane returns Rec.709 luminance (0..1) per pixel.
func lumaPlane(img *image.NRGBA) []float32 {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	out := make([]float32, w*h)
	imgutil.ParallelRows(h, func(y0, y1 int) {
		for y := y0; y < y1; y++ {
			row := img.Pix[y*img.Stride:]
			for x := 0; x < w; x++ {
				p := row[x*4:]
				out[y*w+x] = float32(Luma(float64(p[0])/255, float64(p[1])/255, float64(p[2])/255))
			}
		}
	})
	return out
}

// blurPlane approximates a Gaussian blur (3 box passes) in place.
func blurPlane(p []float32, w, h int, sigma float64) {
	if sigma < 0.3 {
		return
	}
	r := max(1, int(math.Round((math.Sqrt(4*sigma*sigma+1)-1)/2)))
	tmp := make([]float32, len(p))
	for pass := 0; pass < 3; pass++ {
		box1(p, tmp, w, h, r, 1, w)
		box1(tmp, p, h, w, r, w, 1)
	}
}

func box1(src, dst []float32, l, n, r, step, lineStride int) {
	imgutil.ParallelRows(n, func(y0, y1 int) {
		inv := 1 / float32(2*r+1)
		for line := y0; line < y1; line++ {
			base := line * lineStride
			at := func(i int) int { return base + max(0, min(l-1, i))*step }
			var sum float32
			for i := -r; i <= r; i++ {
				sum += src[at(i)]
			}
			for i := 0; i < l; i++ {
				dst[base+i*step] = sum * inv
				sum += src[at(i+r+1)] - src[at(i-r)]
			}
		}
	})
}

// scaleLuma sets each pixel's luminance to newL(x, y, oldL) by scaling RGB,
// which preserves hue and saturation.
func scaleLuma(img *image.NRGBA, luma []float32, newL func(i int, l float64) float64) {
	w := img.Rect.Dx()
	imgutil.ParallelRows(img.Rect.Dy(), func(y0, y1 int) {
		for y := y0; y < y1; y++ {
			for x := 0; x < w; x++ {
				i := y*w + x
				p := img.Pix[y*img.Stride+x*4:]
				if p[3] == 0 {
					continue
				}
				l := float64(luma[i])
				nl := clamp01(newL(i, l))
				if l < 1e-4 {
					p[0], p[1], p[2] = to8(nl), to8(nl), to8(nl)
					continue
				}
				k := nl / l
				p[0], p[1], p[2] = to8(float64(p[0])/255*k), to8(float64(p[1])/255*k), to8(float64(p[2])/255*k)
			}
		}
	})
}

func smoothstep(e0, e1, x float64) float64 {
	if e1 == e0 {
		if x < e0 {
			return 0
		}
		return 1
	}
	t := clamp01((x - e0) / (e1 - e0))
	return t * t * (3 - 2*t)
}

// hash2 is a deterministic pseudo-random value in [0,1) for integer lattice
// points, so noise looks identical in the preview and in the print.
func hash2(x, y int, seed uint32) float64 {
	h := uint32(x)*374761393 + uint32(y)*668265263 + seed*2246822519
	h = (h ^ (h >> 13)) * 1274126177
	h ^= h >> 16
	return float64(h) / 4294967296
}
