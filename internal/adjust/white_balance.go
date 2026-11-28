package adjust

import "sheetsmith/internal/params"

func init() {
	Register(120, RGBCurves(Info{
		ID: "white-balance", Name: "White Balance", Category: "Color",
		Params: []params.Spec{
			params.Slider("temperature", "Temperature", -100, 100, 0, 1).WithHelp("Cool (blue) ← → Warm (orange)"),
			params.Slider("tint", "Tint", -100, 100, 0, 1).WithHelp("Green ← → Magenta"),
		},
	}, func(v params.Values) (Curve, Curve, Curve) {
		t := v.Float("temperature", 0) / 100 * 0.4
		n := v.Float("tint", 0) / 100 * 0.3
		gain := func(k float64) Curve {
			return func(c float64) float64 { return srgbGain(c, k) }
		}
		return gain(1 + t + n*0.5), gain(1 - n), gain(1 - t + n*0.5)
	}))
}

// srgbGain multiplies a channel in linear light.
func srgbGain(c, k float64) float64 { return linearToSRGB(clamp01(srgbToLinear(c) * k)) }
