package adjust

import (
	"image"
	"math"

	"sheetsmith/internal/imgutil"
	"sheetsmith/internal/params"
)

func init() {
	Register(235, New(Info{
		ID: "threshold", Name: "Threshold / Stencil", Category: "Effects",
		Params: []params.Spec{
			params.Slider("level", "Level", 0, 255, 128, 1),
			params.Slider("smooth", "Edge softness", 0, 64, 4, 1),
			params.Color("dark", "Dark color", "#000000"),
			params.Color("light", "Light color", "#ffffff"),
			params.Toggle("stencil", "Make light areas transparent", false).WithHelp("Turns the image into a stencil / cut-out"),
		},
	}, func(img *image.NRGBA, v params.Values, _ Context) {
		lv, sm := v.Float("level", 128)/255, math.Max(v.Float("smooth", 4)/255, 0.5/255)
		dk, _ := params.ParseHexColor(v.String("dark", "#000000"))
		lt, _ := params.ParseHexColor(v.String("light", "#ffffff"))
		stencil := v.Bool("stencil", false)
		eachPixel(img, func(p []uint8) {
			t := smoothstep(lv-sm/2, lv+sm/2, Luma(float64(p[0]), float64(p[1]), float64(p[2]))/255)
			if stencil {
				p[0], p[1], p[2] = dk.R, dk.G, dk.B
				p[3] = uint8(float64(p[3])*(1-t) + 0.5)
				return
			}
			p[0] = uint8(float64(dk.R)*(1-t) + float64(lt.R)*t + 0.5)
			p[1] = uint8(float64(dk.G)*(1-t) + float64(lt.G)*t + 0.5)
			p[2] = uint8(float64(dk.B)*(1-t) + float64(lt.B)*t + 0.5)
		})
	}))

	Register(240, New(Info{
		ID: "vignette", Name: "Vignette", Category: "Effects",
		Params: []params.Spec{
			params.Slider("amount", "Amount", -100, 100, -50, 1).WithHelp("Negative darkens the edges, positive lightens"),
			params.Slider("size", "Size", 0, 100, 50, 1),
			params.Slider("feather", "Feather", 0, 100, 60, 1),
		},
	}, func(img *image.NRGBA, v params.Values, _ Context) {
		a := v.Float("amount", -50) / 100
		size := 0.3 + v.Float("size", 50)/100*0.9
		feather := 0.05 + v.Float("feather", 60)/100*0.9
		w, h := img.Rect.Dx(), img.Rect.Dy()
		imgutil.ParallelRows(h, func(y0, y1 int) {
			for y := y0; y < y1; y++ {
				ny := (float64(y)+0.5)/float64(h)*2 - 1
				for x := 0; x < w; x++ {
					p := img.Pix[y*img.Stride+x*4:]
					if p[3] == 0 {
						continue
					}
					nx := (float64(x)+0.5)/float64(w)*2 - 1
					t := smoothstep(size-feather/2, size+feather/2, math.Hypot(nx, ny)/math.Sqrt2*1.2) * math.Abs(a)
					for c := 0; c < 3; c++ {
						f := float64(p[c]) / 255
						if a < 0 {
							f *= 1 - t
						} else {
							f += (1 - f) * t
						}
						p[c] = to8(f)
					}
				}
			}
		})
	}))

	Register(250, New(Info{
		ID: "grain", Name: "Film Grain", Category: "Effects",
		Params: []params.Spec{
			params.Slider("amount", "Amount", 0, 100, 25, 1),
			params.Slider("size", "Grain size", 0.2, 5, 0.6, 0.1).WithUnit("pt"),
			params.Toggle("color", "Color grain", false),
			params.Number("seed", "Seed", 0, 9999, 1, 1).WithHelp("Change for a different grain pattern"),
		},
	}, func(img *image.NRGBA, v params.Values, ctx Context) {
		amt := v.Float("amount", 25) / 100 * 0.35
		cell := v.Float("size", 0.6) * ctx.PxPerPt // lattice spacing in pixels
		seed := uint32(v.Int("seed", 1))
		color := v.Bool("color", false)
		noise := func(x, y float64, s uint32) float64 { // smooth value noise, -0.5..0.5
			gx, gy := x/cell, y/cell
			ix, iy := int(math.Floor(gx)), int(math.Floor(gy))
			fx, fy := gx-float64(ix), gy-float64(iy)
			fx, fy = fx*fx*(3-2*fx), fy*fy*(3-2*fy)
			a, b := hash2(ix, iy, s), hash2(ix+1, iy, s)
			c, d := hash2(ix, iy+1, s), hash2(ix+1, iy+1, s)
			return a + (b-a)*fx + (c-a)*fy + (a-b-c+d)*fx*fy - 0.5
		}
		w := img.Rect.Dx()
		imgutil.ParallelRows(img.Rect.Dy(), func(y0, y1 int) {
			for y := y0; y < y1; y++ {
				for x := 0; x < w; x++ {
					p := img.Pix[y*img.Stride+x*4:]
					if p[3] == 0 {
						continue
					}
					fx, fy := float64(x), float64(y)
					n := noise(fx, fy, seed)
					for c := 0; c < 3; c++ {
						if color {
							n = noise(fx, fy, seed+uint32(c)*7919)
						}
						f := float64(p[c]) / 255
						mid := 1 - math.Abs(2*f-1)*0.6 // less grain in deep shadows/highlights
						p[c] = to8(f + n*2*amt*mid)
					}
				}
			}
		})
	}))

	Register(270, New(Info{
		ID: "pixelate", Name: "Pixelate", Category: "Effects",
		Params: []params.Spec{params.Slider("size", "Block size", 1, 40, 6, 0.5).WithUnit("pt")},
	}, func(img *image.NRGBA, v params.Values, ctx Context) {
		bs := v.Float("size", 6) * ctx.PxPerPt
		if bs < 1.5 {
			return
		}
		w, h := img.Rect.Dx(), img.Rect.Dy()
		nx, ny := int(math.Ceil(float64(w)/bs)), int(math.Ceil(float64(h)/bs))
		for by := 0; by < ny; by++ {
			y0, y1 := int(float64(by)*bs), min(h, int(float64(by+1)*bs))
			for bx := 0; bx < nx; bx++ {
				x0, x1 := int(float64(bx)*bs), min(w, int(float64(bx+1)*bs))
				var r, g, b, a, n float64
				for y := y0; y < y1; y++ {
					for x := x0; x < x1; x++ {
						p := img.Pix[y*img.Stride+x*4:]
						al := float64(p[3])
						r, g, b, a, n = r+float64(p[0])*al, g+float64(p[1])*al, b+float64(p[2])*al, a+al, n+1
					}
				}
				if n == 0 {
					continue
				}
				var c [4]uint8
				if a > 0 {
					c = [4]uint8{uint8(r/a + 0.5), uint8(g/a + 0.5), uint8(b/a + 0.5), uint8(a/n + 0.5)}
				}
				for y := y0; y < y1; y++ {
					for x := x0; x < x1; x++ {
						copy(img.Pix[y*img.Stride+x*4:], c[:])
					}
				}
			}
		}
	}))
}
