package adjust

import (
	"math"

	"sheetsmith/internal/params"
)

func init() {
	// Channel mixer: each output channel is a weighted mix of R, G, B.
	var mix []params.Spec
	for _, out := range []struct{ k, label string }{{"r", "Red output"}, {"g", "Green output"}, {"b", "Blue output"}} {
		for _, in := range []string{"r", "g", "b"} {
			def := 0.0
			if in == out.k {
				def = 100
			}
			name := map[string]string{"r": "Red", "g": "Green", "b": "Blue"}[in]
			mix = append(mix, params.Slider(out.k+in, name, -200, 200, def, 1).WithUnit("%").WithGroup(out.label))
		}
	}
	mix = append(mix, params.Toggle("mono", "Monochrome (uses red output)", false))
	Register(140, PerPixel(Info{ID: "channel-mixer", Name: "Channel Mixer", Category: "Color", Params: mix},
		func(v params.Values) PixelFunc {
			var m [3][3]float64
			for i, o := range "rgb" {
				for j, c := range "rgb" {
					m[i][j] = v.Float(string(o)+string(c), 0) / 100
				}
			}
			mono := v.Bool("mono", false)
			return func(r, g, b float64) (float64, float64, float64) {
				row := func(i int) float64 { return m[i][0]*r + m[i][1]*g + m[i][2]*b }
				if mono {
					l := row(0)
					return l, l, l
				}
				return row(0), row(1), row(2)
			}
		}))

	// Selective color: adjust CMYK amounts within one color family, like
	// Photoshop's Image › Adjustments › Selective Color.
	ranges := []struct{ k, label string }{
		{"reds", "Reds"}, {"yellows", "Yellows"}, {"greens", "Greens"}, {"cyans", "Cyans"}, {"blues", "Blues"},
		{"magentas", "Magentas"}, {"whites", "Whites"}, {"neutrals", "Neutrals"}, {"blacks", "Blacks"},
	}
	opts := make([]params.Option, len(ranges))
	keys := make([]string, len(ranges))
	for i, r := range ranges {
		opts[i], keys[i] = params.Opt(r.k, r.label), r.k
	}
	sel := []params.Spec{
		params.Select("range", "Colors", "reds", opts...),
		params.Select("method", "Method", "relative", params.Opt("relative", "Relative"), params.Opt("absolute", "Absolute")),
	}
	for _, r := range ranges {
		for _, ink := range []struct{ k, label string }{{"c", "Cyan"}, {"m", "Magenta"}, {"y", "Yellow"}, {"k", "Black"}} {
			sel = append(sel, params.Slider(r.k+"_"+ink.k, ink.label, -100, 100, 0, 1).WithUnit("%").ShownWhen("range", r.k))
		}
	}
	Register(150, PerPixel(Info{ID: "selective-color", Name: "Selective Color", Category: "Color", Params: sel},
		func(v params.Values) PixelFunc {
			type adj struct{ c, m, y, k float64 }
			var a [9]adj
			for i, r := range keys {
				a[i] = adj{v.Float(r+"_c", 0) / 100, v.Float(r+"_m", 0) / 100, v.Float(r+"_y", 0) / 100, v.Float(r+"_k", 0) / 100}
			}
			relative := v.String("method", "relative") == "relative"
			return func(r, g, b float64) (float64, float64, float64) {
				mx, mn := math.Max(r, math.Max(g, b)), math.Min(r, math.Min(g, b))
				var wgt [9]float64
				// Hue families: strength is how much the dominant pair exceeds the rest.
				switch {
				case r == mx && b == mn:
					wgt[0], wgt[1] = r-g, g-b // reds, yellows
				case r == mx && g == mn:
					wgt[0], wgt[5] = r-b, b-g // reds, magentas
				case g == mx && b == mn:
					wgt[2], wgt[1] = g-r, r-b // greens, yellows
				case g == mx && r == mn:
					wgt[2], wgt[3] = g-b, b-r // greens, cyans
				case b == mx && r == mn:
					wgt[4], wgt[3] = b-g, g-r // blues, cyans
				case b == mx && g == mn:
					wgt[4], wgt[5] = b-r, r-g // blues, magentas
				}
				wgt[6] = math.Max(0, mn*2-1)                              // whites
				wgt[8] = math.Max(0, 1-mx*2)                              // blacks
				wgt[7] = math.Max(0, 1-math.Abs(mx-0.5)-math.Abs(mn-0.5)) // neutrals
				out := [3]float64{r, g, b}
				for i, w := range wgt {
					if w <= 0 {
						continue
					}
					inks := [3]float64{a[i].c, a[i].m, a[i].y}
					for c := 0; c < 3; c++ {
						d := inks[c] + a[i].k // more ink = less of that channel
						base := 1.0
						if relative {
							base = 1 - out[c] // ink already present
							if d < 0 {
								base = out[c]
							}
						}
						out[c] -= d * base * w
					}
				}
				return out[0], out[1], out[2]
			}
		}))

	Register(160, PerPixel(Info{
		ID: "gradient-map", Name: "Gradient Map", Category: "Color",
		Params: []params.Spec{
			params.Color("shadow", "Shadows", "#14213d"),
			params.Toggle("useMid", "Use midtone color", true),
			params.Color("mid", "Midtones", "#e63946").ShownWhen("useMid", "true"),
			params.Color("highlight", "Highlights", "#fcbf49"),
			params.Toggle("reverse", "Reverse", false),
			params.Slider("amount", "Amount", 0, 100, 100, 1).WithUnit("%"),
		},
	}, func(v params.Values) PixelFunc {
		col := func(k, def string) [3]float64 {
			c, _ := params.ParseHexColor(v.String(k, def))
			return [3]float64{float64(c.R) / 255, float64(c.G) / 255, float64(c.B) / 255}
		}
		stops := [][3]float64{col("shadow", "#000000")}
		if v.Bool("useMid", true) {
			stops = append(stops, col("mid", "#808080"))
		}
		stops = append(stops, col("highlight", "#ffffff"))
		rev, amt := v.Bool("reverse", false), v.Float("amount", 100)/100
		return func(r, g, b float64) (float64, float64, float64) {
			t := clamp01(Luma(r, g, b))
			if rev {
				t = 1 - t
			}
			seg := t * float64(len(stops)-1)
			i := min(int(seg), len(stops)-2)
			f := seg - float64(i)
			var o [3]float64
			for c := 0; c < 3; c++ {
				o[c] = stops[i][c] + (stops[i+1][c]-stops[i][c])*f
			}
			return r + (o[0]-r)*amt, g + (o[1]-g)*amt, b + (o[2]-b)*amt
		}
	}))
}
