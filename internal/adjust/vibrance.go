package adjust

import "sheetsmith/internal/params"

func init() {
	Register(110, PerPixel(Info{
		ID: "vibrance", Name: "Vibrance", Category: "Color",
		Params: []params.Spec{
			params.Slider("vibrance", "Vibrance", -100, 100, 0, 1).
				WithHelp("Boosts muted colors more than already-saturated ones"),
		},
	}, func(v params.Values) PixelFunc {
		amt := v.Float("vibrance", 0) / 100
		return func(r, g, b float64) (float64, float64, float64) {
			mx := max(r, g, b)
			avg := (r + g + b) / 3
			k := amt * (1 - (mx-avg)*3) // less effect on saturated pixels
			if k < -1 {
				k = -1
			}
			l := Luma(r, g, b)
			return l + (r-l)*(1+k), l + (g-l)*(1+k), l + (b-l)*(1+k)
		}
	}))
}
