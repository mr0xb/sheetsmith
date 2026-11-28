package adjust

import (
	"math"

	"sheetsmith/internal/params"
)

func init() {
	Register(20, ChannelCurve(Info{
		ID: "exposure", Name: "Exposure", Category: "Light",
		Params: []params.Spec{
			params.Slider("exposure", "Exposure", -3, 3, 0, 0.01).WithUnit("EV"),
			params.Slider("offset", "Offset", -0.5, 0.5, 0, 0.001),
			params.Slider("gamma", "Gamma", 0.1, 3, 1, 0.01),
		},
	}, func(v params.Values) Curve {
		gain := math.Pow(2, v.Float("exposure", 0))
		off := v.Float("offset", 0)
		invGamma := 1 / v.Float("gamma", 1)
		return func(c float64) float64 {
			// Exposure works in linear light, like a camera's stops.
			lin := srgbToLinear(c)*gain + off
			return math.Pow(clamp01(linearToSRGB(clamp01(lin))), invGamma)
		}
	}))
}
