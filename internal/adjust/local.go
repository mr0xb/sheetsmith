package adjust

import (
	"image"
	"math"

	"sheetsmith/internal/params"
)

// Adjustments driven by a blurred luminance mask (local tone).

func init() {
	Register(40, New(Info{
		ID: "shadows-highlights", Name: "Shadows / Highlights", Category: "Light",
		Params: []params.Spec{
			params.Slider("shadows", "Shadows", 0, 100, 0, 1).WithHelp("Lifts dark areas"),
			params.Slider("highlights", "Highlights", 0, 100, 0, 1).WithHelp("Recovers bright areas"),
			params.Slider("radius", "Radius", 1, 50, 12, 0.5).WithUnit("pt").WithHelp("Size of the area each pixel is compared with"),
		},
	}, func(img *image.NRGBA, v params.Values, ctx Context) {
		s, h := v.Float("shadows", 0)/100, v.Float("highlights", 0)/100
		if s == 0 && h == 0 {
			return
		}
		w, ht := img.Rect.Dx(), img.Rect.Dy()
		luma := lumaPlane(img)
		mask := append([]float32(nil), luma...)
		blurPlane(mask, w, ht, v.Float("radius", 12)*ctx.PxPerPt)
		scaleLuma(img, luma, func(i int, l float64) float64 {
			m := float64(mask[i])
			sw := 1 - smoothstep(0, 0.6, m) // dark surroundings
			hw := smoothstep(0.4, 1, m)     // bright surroundings
			l += s * sw * (1 - l) * 0.75 * math.Sqrt(math.Max(l, 0.0001))
			l -= h * hw * smoothstep(0.5, 1, l) * 0.3 // only the brightest tones, gently
			return l
		})
	}))

	Register(320, New(Info{
		ID: "clarity", Name: "Clarity", Category: "Detail",
		Params: []params.Spec{
			params.Slider("amount", "Amount", -100, 100, 0, 1).WithHelp("Midtone contrast; negative softens"),
			params.Slider("radius", "Radius", 1, 40, 10, 0.5).WithUnit("pt"),
		},
	}, func(img *image.NRGBA, v params.Values, ctx Context) {
		a := v.Float("amount", 0) / 100
		if a == 0 {
			return
		}
		w, h := img.Rect.Dx(), img.Rect.Dy()
		luma := lumaPlane(img)
		blur := append([]float32(nil), luma...)
		blurPlane(blur, w, h, v.Float("radius", 10)*ctx.PxPerPt)
		scaleLuma(img, luma, func(i int, l float64) float64 {
			mid := 1 - math.Pow(2*l-1, 2) // strongest in midtones
			detail := l - float64(blur[i])
			detail = math.Max(-0.15, math.Min(0.15, detail)) // limit halos at hard edges
			return l + detail*a*0.9*mid
		})
	}))
}
