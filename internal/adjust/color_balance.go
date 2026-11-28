package adjust

import "sheetsmith/internal/params"

// Color balance shifts colors separately in the shadows, midtones and
// highlights, like Photoshop's Image > Adjustments > Color Balance.
func init() {
	var specs []params.Spec
	for _, rng := range []struct{ key, label string }{{"s", "Shadows"}, {"m", "Midtones"}, {"h", "Highlights"}} {
		specs = append(specs,
			params.Slider(rng.key+"CR", "Cyan ↔ Red", -100, 100, 0, 1).WithGroup(rng.label),
			params.Slider(rng.key+"MG", "Magenta ↔ Green", -100, 100, 0, 1).WithGroup(rng.label),
			params.Slider(rng.key+"YB", "Yellow ↔ Blue", -100, 100, 0, 1).WithGroup(rng.label),
		)
	}
	specs = append(specs, params.Toggle("preserveLum", "Preserve luminosity", true))

	Register(130, PerPixel(Info{ID: "color-balance", Name: "Color Balance", Category: "Color", Params: specs},
		func(v params.Values) PixelFunc {
			get := func(k string) float64 { return v.Float(k, 0) / 100 }
			ch := func(axis string) Curve {
				s, m, h := get("s"+axis), get("m"+axis), get("h"+axis)
				return func(c float64) float64 {
					return c + s*shadowW(c) + m*midW(c) + h*highW(c)
				}
			}
			cr, cg, cb := lut(ch("CR")), lut(ch("MG")), lut(ch("YB"))
			preserve := v.Bool("preserveLum", true)
			return func(r, g, b float64) (float64, float64, float64) {
				nr := float64(cr[to8(r)]) / 255
				ng := float64(cg[to8(g)]) / 255
				nb := float64(cb[to8(b)]) / 255
				if preserve {
					h, s, _ := rgbToHSL(nr, ng, nb)
					_, _, l := rgbToHSL(r, g, b)
					return hslToRGB(h, s, l)
				}
				return nr, ng, nb
			}
		}))
}

// Tonal-range weights (after GIMP's color balance).
const cbA, cbB, cbScale = 0.25, 0.333, 0.7

func shadowW(l float64) float64 { return clamp01((l-cbB)/-cbA+0.5) * cbScale }
func midW(l float64) float64 {
	return clamp01((l-cbB)/cbA+0.5) * clamp01((l+cbB-1)/-cbA+0.5) * cbScale
}
func highW(l float64) float64 { return clamp01((l+cbB-1)/cbA+0.5) * cbScale }
