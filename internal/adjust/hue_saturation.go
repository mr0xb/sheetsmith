package adjust

import "sheetsmith/internal/params"

func init() {
	Register(100, PerPixel(Info{
		ID: "hue-saturation", Name: "Hue / Saturation", Category: "Color",
		Params: []params.Spec{
			params.Slider("hue", "Hue", -180, 180, 0, 1).WithUnit("°"),
			params.Slider("saturation", "Saturation", -100, 100, 0, 1),
			params.Slider("lightness", "Lightness", -100, 100, 0, 1),
		},
	}, func(v params.Values) PixelFunc {
		dh := v.Float("hue", 0) / 360
		ds := v.Float("saturation", 0) / 100
		dl := v.Float("lightness", 0) / 100
		return func(r, g, b float64) (float64, float64, float64) {
			h, s, l := rgbToHSL(r, g, b)
			h += dh
			if ds > 0 {
				s += (1 - s) * ds
			} else {
				s *= 1 + ds
			}
			if dl > 0 {
				l += (1 - l) * dl
			} else {
				l *= 1 + dl
			}
			return hslToRGB(h, clamp01(s), clamp01(l))
		}
	}))
}
