package adjust

import (
	"image"
	"math"

	"sheetsmith/internal/imgutil"
	"sheetsmith/internal/params"
)

// Spatial filters. Radii are in points (1/72 in) and converted to pixels
// with Context.PxPerPt, so a blur looks the same in the preview and in print.

func init() {
	Register(300, New(Info{
		ID: "blur", Name: "Gaussian Blur", Category: "Detail",
		Params: []params.Spec{params.Slider("radius", "Radius", 0, 20, 1, 0.1).WithUnit("pt")},
	}, func(img *image.NRGBA, v params.Values, ctx Context) {
		sigma := v.Float("radius", 1) * ctx.PxPerPt
		if sigma < 0.3 {
			return
		}
		blurred := gaussian(img, sigma)
		copy(img.Pix, blurred.Pix)
	}))

	Register(310, New(Info{
		ID: "sharpen", Name: "Sharpen (Unsharp Mask)", Category: "Detail",
		Params: []params.Spec{
			params.Slider("amount", "Amount", 0, 300, 80, 1).WithUnit("%"),
			params.Slider("radius", "Radius", 0.1, 5, 0.5, 0.1).WithUnit("pt"),
			params.Slider("threshold", "Threshold", 0, 64, 2, 1),
		},
	}, func(img *image.NRGBA, v params.Values, ctx Context) {
		sigma := v.Float("radius", 0.5) * ctx.PxPerPt
		amt := v.Float("amount", 80) / 100
		th := v.Float("threshold", 2)
		if sigma < 0.3 || amt == 0 {
			return
		}
		blurred := gaussian(img, sigma)
		w := img.Rect.Dx()
		imgutil.ParallelRows(img.Rect.Dy(), func(y0, y1 int) {
			for y := y0; y < y1; y++ {
				o := img.Pix[y*img.Stride : y*img.Stride+w*4]
				b := blurred.Pix[y*blurred.Stride : y*blurred.Stride+w*4]
				for i := 0; i < len(o); i += 4 {
					for c := 0; c < 3; c++ {
						d := float64(o[i+c]) - float64(b[i+c])
						if math.Abs(d) >= th {
							o[i+c] = to8((float64(o[i+c]) + d*amt) / 255)
						}
					}
				}
			}
		})
	}))
}

// gaussian approximates a Gaussian blur with three box-blur passes on
// premultiplied colors (so transparent edges don't bleed dark fringes).
func gaussian(img *image.NRGBA, sigma float64) *image.NRGBA {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	buf := make([]float32, w*h*4)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			s := img.Pix[y*img.Stride+x*4:]
			a := float32(s[3]) / 255
			d := buf[(y*w+x)*4:]
			d[0], d[1], d[2], d[3] = float32(s[0])*a, float32(s[1])*a, float32(s[2])*a, float32(s[3])
		}
	}
	r := int(math.Round((math.Sqrt(4*sigma*sigma+1) - 1) / 2)) // box radius for 3 passes
	if r < 1 {
		r = 1
	}
	tmp := make([]float32, len(buf))
	for pass := 0; pass < 3; pass++ {
		boxPass(buf, tmp, w, h, r, 4, w*4) // horizontal
		boxPass(tmp, buf, h, w, r, w*4, 4) // vertical
	}
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < w*h; i++ {
		s := buf[i*4:]
		d := out.Pix[i*4:]
		a := s[3]
		if a <= 0 {
			continue
		}
		k := 255 / a
		d[0], d[1], d[2], d[3] = clamp8(s[0]*k), clamp8(s[1]*k), clamp8(s[2]*k), clamp8(a)
	}
	return out
}

// boxPass blurs n lines of length l. step is the stride between samples in a
// line and lineStride the stride between lines (both in floats).
func boxPass(src, dst []float32, l, n, r, step, lineStride int) {
	imgutil.ParallelRows(n, func(y0, y1 int) {
		inv := 1 / float32(2*r+1)
		for line := y0; line < y1; line++ {
			base := line * lineStride
			at := func(i int) int { return base + max(0, min(l-1, i))*step }
			for c := 0; c < 4; c++ {
				var sum float32
				for i := -r; i <= r; i++ {
					sum += src[at(i)+c]
				}
				for i := 0; i < l; i++ {
					dst[base+i*step+c] = sum * inv
					sum += src[at(i+r+1)+c] - src[at(i-r)+c]
				}
			}
		}
	})
}

func clamp8(v float32) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(v + 0.5)
}
