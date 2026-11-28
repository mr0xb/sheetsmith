package adjust

import "sheetsmith/internal/params"

func init() {
	Register(200, PerPixel(Info{
		ID: "black-white", Name: "Black & White", Category: "Effects",
		Params: []params.Spec{params.Slider("amount", "Amount", 0, 100, 100, 1).WithUnit("%")},
	}, func(v params.Values) PixelFunc {
		a := v.Float("amount", 100) / 100
		return func(r, g, b float64) (float64, float64, float64) {
			l := Luma(r, g, b)
			return r + (l-r)*a, g + (l-g)*a, b + (l-b)*a
		}
	}))

	Register(210, PerPixel(Info{
		ID: "colorize", Name: "Colorize / Duotone", Category: "Effects",
		Params: []params.Spec{
			params.Color("shadow", "Shadow color", "#1a1033"),
			params.Color("highlight", "Highlight color", "#ffd27f"),
			params.Slider("amount", "Amount", 0, 100, 100, 1).WithUnit("%"),
		},
	}, func(v params.Values) PixelFunc {
		sc, _ := params.ParseHexColor(v.String("shadow", "#000000"))
		hc, _ := params.ParseHexColor(v.String("highlight", "#ffffff"))
		a := v.Float("amount", 100) / 100
		s := [3]float64{float64(sc.R) / 255, float64(sc.G) / 255, float64(sc.B) / 255}
		h := [3]float64{float64(hc.R) / 255, float64(hc.G) / 255, float64(hc.B) / 255}
		return func(r, g, b float64) (float64, float64, float64) {
			l := Luma(r, g, b)
			mix := func(orig float64, i int) float64 {
				return orig + (s[i]+(h[i]-s[i])*l-orig)*a
			}
			return mix(r, 0), mix(g, 1), mix(b, 2)
		}
	}))

	Register(220, ChannelCurve(Info{
		ID: "invert", Name: "Invert", Category: "Effects",
		Params: []params.Spec{params.Slider("amount", "Amount", 0, 100, 100, 1).WithUnit("%")},
	}, func(v params.Values) Curve {
		a := v.Float("amount", 100) / 100
		return func(c float64) float64 { return c + (1-2*c)*a }
	}))

	Register(230, ChannelCurve(Info{
		ID: "posterize", Name: "Posterize", Category: "Effects",
		Params: []params.Spec{params.Slider("levels", "Levels", 2, 32, 6, 1)},
	}, func(v params.Values) Curve {
		n := float64(v.Int("levels", 6) - 1)
		return func(c float64) float64 { return float64(int(c*n+0.5)) / n }
	}))
}
