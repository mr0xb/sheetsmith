package adjust

import (
	"image"
	"math"

	"sheetsmith/internal/imgutil"
	"sheetsmith/internal/params"
)

func init() {
	Register(260, New(Info{
		ID: "halftone", Name: "Halftone / Pop Art", Category: "Effects",
		Params: []params.Spec{
			params.Select("style", "Style", "mono",
				params.Opt("mono", "Ink dots"), params.Opt("color", "Color dots (pop art)"), params.Opt("cmy", "CMY print")),
			params.Slider("size", "Dot spacing", 1, 20, 4, 0.1).WithUnit("pt"),
			params.Slider("angle", "Angle", 0, 90, 45, 1).WithUnit("°").ShownWhen("style", "mono", "color"),
			params.Color("ink", "Ink color", "#111111").ShownWhen("style", "mono"),
			params.Color("paper", "Paper color", "#ffffff"),
		},
	}, func(img *image.NRGBA, v params.Values, ctx Context) {
		cell := v.Float("size", 4) * ctx.PxPerPt
		if cell < 2 {
			return
		}
		src := imgutil.Clone(img)
		paper, _ := params.ParseHexColor(v.String("paper", "#ffffff"))
		ink, _ := params.ParseHexColor(v.String("ink", "#111111"))
		pf := [3]float64{float64(paper.R) / 255, float64(paper.G) / 255, float64(paper.B) / 255}
		style := v.String("style", "mono")
		angle := v.Float("angle", 45) * math.Pi / 180

		// sample reads the source color at a lattice center (clamped).
		w, h := img.Rect.Dx(), img.Rect.Dy()
		sample := func(x, y float64) [3]float64 {
			ix, iy := max(0, min(w-1, int(x))), max(0, min(h-1, int(y)))
			p := src.Pix[iy*src.Stride+ix*4:]
			return [3]float64{float64(p[0]) / 255, float64(p[1]) / 255, float64(p[2]) / 255}
		}
		// coverage of a dot of the given darkness at the pixel, anti-aliased.
		dot := func(x, y, ang float64, darkness func(cx, cy float64) float64) float64 {
			cs, sn := math.Cos(ang), math.Sin(ang)
			u, vv := (x*cs+y*sn)/cell, (-x*sn+y*cs)/cell
			cu, cv := math.Floor(u)+0.5, math.Floor(vv)+0.5
			cx, cy := (cu*cs-cv*sn)*cell, (cu*sn+cv*cs)*cell
			r := math.Sqrt(clamp01(darkness(cx, cy))) * cell * 0.71
			d := math.Hypot(x-cx, y-cy)
			return clamp01(r - d + 0.5)
		}
		imgutil.ParallelRows(h, func(y0, y1 int) {
			for y := y0; y < y1; y++ {
				for x := 0; x < w; x++ {
					p := img.Pix[y*img.Stride+x*4:]
					if p[3] == 0 {
						continue
					}
					fx, fy := float64(x)+0.5, float64(y)+0.5
					out := pf
					switch style {
					case "cmy": // subtractive inks at classic screen angles
						angs := [3]float64{15, 75, 0}
						for c := 0; c < 3; c++ {
							cov := dot(fx, fy, angs[c]*math.Pi/180, func(cx, cy float64) float64 { return 1 - sample(cx, cy)[c] })
							out[c] *= 1 - cov
						}
					case "color":
						var col [3]float64
						cov := dot(fx, fy, angle, func(cx, cy float64) float64 {
							col = sample(cx, cy)
							return 1 - Luma(col[0], col[1], col[2])*0.85
						})
						for c := 0; c < 3; c++ {
							out[c] = pf[c] + (col[c]-pf[c])*cov
						}
					default:
						cov := dot(fx, fy, angle, func(cx, cy float64) float64 {
							c := sample(cx, cy)
							return 1 - Luma(c[0], c[1], c[2])
						})
						in := [3]float64{float64(ink.R) / 255, float64(ink.G) / 255, float64(ink.B) / 255}
						for c := 0; c < 3; c++ {
							out[c] = pf[c] + (in[c]-pf[c])*cov
						}
					}
					p[0], p[1], p[2] = to8(out[0]), to8(out[1]), to8(out[2])
				}
			}
		})
	}))
}
