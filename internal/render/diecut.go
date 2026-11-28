package render

import (
	"image"
	"math"

	"sheetsmith/internal/imgutil"
	"sheetsmith/internal/params"
)

// Die-cut stickers: a backing (usually white) that follows the artwork's
// outline at a set distance, with the cut line traced along it. The shape
// comes from the artwork's transparency after adjustments, so Remove
// Background on a photo works too.

// dieCutSpecs are the per-sticker controls (part of TransformSpecs).
func dieCutSpecs() []params.Spec {
	on := func(s params.Spec) params.Spec { return s.WithGroup("Die-cut outline").ShownWhen("dieCut", "true") }
	return []params.Spec{
		params.Toggle("dieCut", "Die-cut outline", false).WithGroup("Die-cut outline").
			WithHelp("Adds a backing around the artwork's shape and cuts along it. Needs a transparent background (use Remove Background)."),
		on(params.Length("dieCutWidth", "Outline width", 0.5, 72, 6)),
		on(params.Color("dieCutColor", "Outline color", "#ffffff")),
		on(params.Length("dieCutSmooth", "Smoothing", 0, 36, 4).WithHelp("Fills narrow gaps and rounds inside corners so the cutter can follow the line")),
	}
}

// dieCut holds a sticker's outline settings in pixels.
type dieCut struct {
	widthPx, smoothPx float64
	color             params.RGB
}

func dieCutFrom(t params.Values, pxPerPt float64) (dieCut, bool) {
	if !t.Bool("dieCut", false) {
		return dieCut{}, false
	}
	c, _ := params.ParseHexColor(t.String("dieCutColor", "#ffffff"))
	return dieCut{t.Float("dieCutWidth", 6) * pxPerPt, t.Float("dieCutSmooth", 4) * pxPerPt, c}, true
}

// outlineCoverage returns, per pixel, how much of it lies inside the outline
// grown `grow` pixels around the artwork (0..1, anti-aliased), with interior
// holes filled. The artwork is wherever alpha >= 50%.
func outlineCoverage(img *image.NRGBA, grow, smooth float64) []float32 {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	n := w * h
	art := make([]bool, n)
	any := false
	for i := 0; i < n; i++ {
		if img.Pix[(i/w)*img.Stride+(i%w)*4+3] >= 128 {
			art[i], any = true, true
		}
	}
	cov := make([]float32, n)
	if !any {
		return cov
	}
	dOut := distanceTo(art, w, h) // distance to the nearest artwork pixel
	if smooth <= 0.5 {
		for i, d := range dOut {
			cov[i] = float32(clamp01(grow - d + 0.5))
		}
	} else {
		// Morphological closing: grow by grow+smooth, then shrink by smooth.
		// This bridges gaps narrower than 2·smooth and rounds inside corners.
		big := make([]bool, n)
		outside := make([]bool, n)
		for i, d := range dOut {
			big[i] = d <= grow+smooth
			outside[i] = !big[i]
		}
		dIn := distanceTo(outside, w, h) // distance to the nearest pixel outside the grown shape
		for i, d := range dIn {
			if !big[i] {
				continue
			}
			cov[i] = float32(clamp01(d - smooth + 0.5))
		}
	}
	fillHoles(cov, w, h)
	return cov
}

// fillHoles marks enclosed transparent areas as inside (a sticker backing has
// no holes): anything not reachable from the border through uncovered
// pixels becomes fully covered.
func fillHoles(cov []float32, w, h int) {
	seen := make([]bool, len(cov))
	stack := []int{}
	push := func(i int) {
		if !seen[i] && cov[i] < 0.5 {
			seen[i] = true
			stack = append(stack, i)
		}
	}
	for x := 0; x < w; x++ {
		push(x)
		push((h-1)*w + x)
	}
	for y := 0; y < h; y++ {
		push(y * w)
		push(y*w + w - 1)
	}
	for len(stack) > 0 {
		i := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		x, y := i%w, i/w
		if x > 0 {
			push(i - 1)
		}
		if x < w-1 {
			push(i + 1)
		}
		if y > 0 {
			push(i - w)
		}
		if y < h-1 {
			push(i + w)
		}
	}
	// Fill enclosed areas, and make solid any soft pixel that doesn't touch
	// the real outside (the rim of a filled hole); the outer edge keeps its
	// anti-aliasing.
	touchesOutside := func(i int) bool {
		x, y := i%w, i/w
		return (x > 0 && seen[i-1]) || (x < w-1 && seen[i+1]) || (y > 0 && seen[i-w]) || (y < h-1 && seen[i+w]) ||
			x == 0 || y == 0 || x == w-1 || y == h-1
	}
	for i := range cov {
		if seen[i] {
			continue
		}
		if cov[i] < 0.5 || (cov[i] < 1 && !touchesOutside(i)) {
			cov[i] = 1
		}
	}
}

// compositeBacking draws a solid backing with the given coverage underneath
// the image.
func compositeBacking(img *image.NRGBA, cov []float32, c params.RGB) {
	w := img.Rect.Dx()
	cr, cg, cb := float64(c.R), float64(c.G), float64(c.B)
	imgutil.ParallelRows(img.Rect.Dy(), func(y0, y1 int) {
		for y := y0; y < y1; y++ {
			for x := 0; x < w; x++ {
				k := float64(cov[y*w+x])
				if k <= 0 {
					continue
				}
				p := img.Pix[y*img.Stride+x*4:]
				a := float64(p[3]) / 255
				oa := a + k*(1-a)
				m := k * (1 - a)
				p[0] = uint8((float64(p[0])*a+cr*m)/oa + 0.5)
				p[1] = uint8((float64(p[1])*a+cg*m)/oa + 0.5)
				p[2] = uint8((float64(p[2])*a+cb*m)/oa + 0.5)
				p[3] = uint8(oa*255 + 0.5)
			}
		}
	})
}

// distanceTo returns each pixel's Euclidean distance to the nearest `true`
// pixel (Felzenszwalb & Huttenlocher's exact linear-time transform).
func distanceTo(feature []bool, w, h int) []float64 {
	const inf = 1e20
	d := make([]float64, w*h)
	for i, f := range feature {
		if !f {
			d[i] = inf
		}
	}
	// Columns, then rows.
	imgutil.ParallelRows(w, func(x0, x1 int) {
		col := make([]float64, h)
		out := make([]float64, h)
		v, z := make([]int, h), make([]float64, h+1)
		for x := x0; x < x1; x++ {
			for y := 0; y < h; y++ {
				col[y] = d[y*w+x]
			}
			edt1(col, out, v, z)
			for y := 0; y < h; y++ {
				d[y*w+x] = out[y]
			}
		}
	})
	imgutil.ParallelRows(h, func(y0, y1 int) {
		row := make([]float64, w)
		out := make([]float64, w)
		v, z := make([]int, w), make([]float64, w+1)
		for y := y0; y < y1; y++ {
			copy(row, d[y*w:(y+1)*w])
			edt1(row, out, v, z)
			for x := 0; x < w; x++ {
				d[y*w+x] = math.Sqrt(out[x])
			}
		}
	})
	return d
}

// edt1 is the 1-D squared distance transform of f into out (lower
// envelope of parabolas). f uses a large finite value for "no feature".
func edt1(f, out []float64, v []int, z []float64) {
	n := len(f)
	k := 0
	v[0] = 0
	z[0], z[1] = math.Inf(-1), math.Inf(1)
	sect := func(q, p int) float64 {
		return ((f[q] + float64(q*q)) - (f[p] + float64(p*p))) / float64(2*q-2*p)
	}
	for q := 1; q < n; q++ {
		s := sect(q, v[k])
		for s <= z[k] {
			k--
			s = sect(q, v[k])
		}
		k++
		v[k] = q
		z[k], z[k+1] = s, math.Inf(1)
	}
	k = 0
	for q := 0; q < n; q++ {
		for z[k+1] < float64(q) {
			k++
		}
		dq := float64(q - v[k])
		out[q] = dq*dq + f[v[k]]
	}
}
