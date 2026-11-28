package adjust

import (
	"image"
	"math"

	"sheetsmith/internal/params"
)

// Automatic corrections measure the sticker's visible pixels, then apply a
// fixed correction. Transparent areas are ignored.

func init() {
	Register(35, New(Info{
		ID: "auto-levels", Name: "Auto Levels", Category: "Light",
		Params: []params.Spec{
			params.Select("method", "Method", "luminance",
				params.Opt("luminance", "Keep colors"), params.Opt("channels", "Per channel (fixes casts)")),
			params.Slider("clip", "Clip", 0, 5, 0.5, 0.1).WithUnit("%").WithHelp("Ignore this share of the darkest and brightest pixels"),
			params.Slider("amount", "Amount", 0, 100, 100, 1).WithUnit("%"),
		},
	}, func(img *image.NRGBA, v params.Values, _ Context) {
		clip := v.Float("clip", 0.5) / 100
		amt := v.Float("amount", 100) / 100
		var lo, hi [3]float64
		if v.String("method", "luminance") == "channels" {
			for c := 0; c < 3; c++ {
				lo[c], hi[c] = percentiles(img, clip, func(p []uint8) uint8 { return p[c] })
			}
		} else {
			l, h := percentiles(img, clip, func(p []uint8) uint8 {
				return uint8(Luma(float64(p[0]), float64(p[1]), float64(p[2])) + 0.5)
			})
			lo, hi = [3]float64{l, l, l}, [3]float64{h, h, h}
		}
		curve := func(c int) Curve {
			span := math.Max(hi[c]-lo[c], 1.0/255)
			return func(x float64) float64 { return x + ((x-lo[c])/span-x)*amt }
		}
		lr, lg, lb := lut(curve(0)), lut(curve(1)), lut(curve(2))
		eachPixel(img, func(p []uint8) { p[0], p[1], p[2] = lr[p[0]], lg[p[1]], lb[p[2]] })
	}))

	Register(125, New(Info{
		ID: "auto-white-balance", Name: "Auto White Balance", Category: "Color",
		Params: []params.Spec{
			params.Select("method", "Method", "gray",
				params.Opt("gray", "Gray world"), params.Opt("white", "Brightest is white")),
			params.Slider("amount", "Amount", 0, 100, 100, 1).WithUnit("%"),
		},
	}, func(img *image.NRGBA, v params.Values, _ Context) {
		var sum [3]float64
		var n float64
		if v.String("method", "gray") == "white" {
			_, cut := percentiles(img, 0.01, func(p []uint8) uint8 {
				return uint8(Luma(float64(p[0]), float64(p[1]), float64(p[2])) + 0.5)
			})
			eachPixelRO(img, func(p []uint8) {
				if Luma(float64(p[0]), float64(p[1]), float64(p[2]))/255 >= cut {
					addLinear(&sum, &n, p)
				}
			})
		} else {
			eachPixelRO(img, func(p []uint8) { addLinear(&sum, &n, p) })
		}
		if n == 0 {
			return
		}
		target := (sum[0] + sum[1] + sum[2]) / 3
		if v.String("method", "gray") == "white" {
			target = math.Max(sum[0], math.Max(sum[1], sum[2]))
		}
		amt := v.Float("amount", 100) / 100
		var c [3]Curve
		for i := range c {
			gain := 1.0
			if sum[i] > 0 {
				gain = math.Max(0.5, math.Min(2, target/sum[i]))
			}
			k := 1 + (gain-1)*amt
			c[i] = func(x float64) float64 { return srgbGain(x, k) }
		}
		lr, lg, lb := lut(c[0]), lut(c[1]), lut(c[2])
		eachPixel(img, func(p []uint8) { p[0], p[1], p[2] = lr[p[0]], lg[p[1]], lb[p[2]] })
	}))
}

// addLinear accumulates a pixel in linear light, where white-balance gains apply.
func addLinear(sum *[3]float64, n *float64, p []uint8) {
	for c := 0; c < 3; c++ {
		sum[c] += srgbToLinear(float64(p[c]) / 255)
	}
	*n++
}

// percentiles returns the clip and 1-clip quantiles (0..1) of a channel over
// visible pixels.
func percentiles(img *image.NRGBA, clip float64, ch func([]uint8) uint8) (lo, hi float64) {
	var hist [256]int
	total := 0
	eachPixelRO(img, func(p []uint8) { hist[ch(p)]++; total++ })
	if total == 0 {
		return 0, 1
	}
	cut := int(clip * float64(total))
	acc := 0
	l := 0
	for i := 0; i < 256; i++ {
		acc += hist[i]
		if acc > cut {
			l = i
			break
		}
	}
	acc = 0
	h := 255
	for i := 255; i >= 0; i-- {
		acc += hist[i]
		if acc > cut {
			h = i
			break
		}
	}
	return float64(l) / 255, float64(h) / 255
}

// eachPixelRO visits visible pixels (alpha >= 128) without modifying them.
func eachPixelRO(img *image.NRGBA, fn func(p []uint8)) {
	w := img.Rect.Dx()
	for y := 0; y < img.Rect.Dy(); y++ {
		row := img.Pix[y*img.Stride : y*img.Stride+w*4]
		for i := 0; i < len(row); i += 4 {
			if row[i+3] >= 128 {
				fn(row[i : i+4 : i+4])
			}
		}
	}
}
