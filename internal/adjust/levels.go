package adjust

import (
	"math"

	"sheetsmith/internal/params"
)

func init() {
	Register(30, ChannelCurve(Info{
		ID: "levels", Name: "Levels", Category: "Light",
		Params: []params.Spec{
			params.Slider("inBlack", "Input black", 0, 254, 0, 1).WithGroup("Input"),
			params.Slider("gamma", "Midtones", 0.1, 9.99, 1, 0.01).WithGroup("Input"),
			params.Slider("inWhite", "Input white", 1, 255, 255, 1).WithGroup("Input"),
			params.Slider("outBlack", "Output black", 0, 255, 0, 1).WithGroup("Output"),
			params.Slider("outWhite", "Output white", 0, 255, 255, 1).WithGroup("Output"),
		},
	}, func(v params.Values) Curve {
		ib, iw := v.Float("inBlack", 0)/255, v.Float("inWhite", 255)/255
		if iw <= ib {
			iw = ib + 1.0/255
		}
		ob, ow := v.Float("outBlack", 0)/255, v.Float("outWhite", 255)/255
		g := 1 / v.Float("gamma", 1)
		return func(c float64) float64 {
			t := clamp01((c - ib) / (iw - ib))
			return ob + math.Pow(t, g)*(ow-ob)
		}
	}))
}
