package adjust

import (
	"math"

	"sheetsmith/internal/params"
)

func init() {
	Register(10, ChannelCurve(Info{
		ID: "brightness-contrast", Name: "Brightness / Contrast", Category: "Light",
		Params: []params.Spec{
			params.Slider("brightness", "Brightness", -100, 100, 0, 1),
			params.Slider("contrast", "Contrast", -100, 100, 0, 1),
		},
	}, func(v params.Values) Curve {
		b := v.Float("brightness", 0) / 100 * 0.5
		k := v.Float("contrast", 0) / 100
		// Positive contrast steepens towards a hard threshold, negative flattens towards grey.
		f := 1 + k
		if k > 0 {
			f = 1 / math.Max(0.01, 1-k)
		}
		return func(c float64) float64 { return (c-0.5)*f + 0.5 + b }
	}))
}
