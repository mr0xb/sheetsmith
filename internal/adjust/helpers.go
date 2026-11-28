package adjust

import (
	"image"
	"math"

	"sheetsmith/internal/imgutil"
	"sheetsmith/internal/params"
)

// Curve maps a channel value in [0,1] to a new value (clamped afterwards).
type Curve func(c float64) float64

// PixelFunc maps a non-premultiplied sRGB color in [0,1] to a new color.
type PixelFunc func(r, g, b float64) (float64, float64, float64)

// funcAdjustment is an Adjustment built from an Info and an apply function.
type funcAdjustment struct {
	info  Info
	apply func(img *image.NRGBA, v params.Values, ctx Context)
}

func (f funcAdjustment) Info() Info { return f.info }
func (f funcAdjustment) Apply(img *image.NRGBA, v params.Values, ctx Context) {
	f.apply(img, v, ctx)
}

// New builds an Adjustment from an Info and an apply function, for
// adjustments that need full control over the pixels.
func New(info Info, apply func(img *image.NRGBA, v params.Values, ctx Context)) Adjustment {
	return funcAdjustment{info: info, apply: apply}
}

// ChannelCurve builds an adjustment that applies one curve to R, G and B.
// prepare is called once per render with the current values.
func ChannelCurve(info Info, prepare func(v params.Values) Curve) Adjustment {
	return RGBCurves(info, func(v params.Values) (Curve, Curve, Curve) {
		c := prepare(v)
		return c, c, c
	})
}

// RGBCurves builds an adjustment with a separate curve per channel.
// Curves are compiled to 256-entry lookup tables, so they are very fast.
func RGBCurves(info Info, prepare func(v params.Values) (r, g, b Curve)) Adjustment {
	return New(info, func(img *image.NRGBA, v params.Values, _ Context) {
		cr, cg, cb := prepare(v)
		lr, lg, lb := lut(cr), lut(cg), lut(cb)
		eachPixel(img, func(p []uint8) {
			p[0], p[1], p[2] = lr[p[0]], lg[p[1]], lb[p[2]]
		})
	})
}

// PerPixel builds an adjustment from an arbitrary color function.
func PerPixel(info Info, prepare func(v params.Values) PixelFunc) Adjustment {
	return New(info, func(img *image.NRGBA, v params.Values, _ Context) {
		fn := prepare(v)
		eachPixel(img, func(p []uint8) {
			r, g, b := fn(float64(p[0])/255, float64(p[1])/255, float64(p[2])/255)
			p[0], p[1], p[2] = to8(r), to8(g), to8(b)
		})
	})
}

func lut(c Curve) *[256]uint8 {
	var t [256]uint8
	for i := range t {
		t[i] = to8(c(float64(i) / 255))
	}
	return &t
}

// eachPixel calls fn with each visible pixel's 4-byte RGBA slice, in parallel.
func eachPixel(img *image.NRGBA, fn func(p []uint8)) {
	w := img.Rect.Dx()
	imgutil.ParallelRows(img.Rect.Dy(), func(y0, y1 int) {
		for y := y0; y < y1; y++ {
			row := img.Pix[y*img.Stride : y*img.Stride+w*4]
			for i := 0; i < len(row); i += 4 {
				if row[i+3] != 0 {
					fn(row[i : i+4 : i+4])
				}
			}
		}
	})
}

func to8(v float64) uint8 {
	if v <= 0 || math.IsNaN(v) {
		return 0
	}
	if v >= 1 {
		return 255
	}
	return uint8(v*255 + 0.5)
}

func clamp01(v float64) float64 { return math.Max(0, math.Min(1, v)) }

// Luma returns Rec. 709 luminance of an sRGB color.
func Luma(r, g, b float64) float64 { return 0.2126*r + 0.7152*g + 0.0722*b }

func srgbToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func linearToSRGB(c float64) float64 {
	if c <= 0.0031308 {
		return c * 12.92
	}
	return 1.055*math.Pow(c, 1/2.4) - 0.055
}

// rgbToHSL / hslToRGB work in [0,1] for all components (h is in turns).
func rgbToHSL(r, g, b float64) (h, s, l float64) {
	mx, mn := math.Max(r, math.Max(g, b)), math.Min(r, math.Min(g, b))
	l = (mx + mn) / 2
	if mx == mn {
		return 0, 0, l
	}
	d := mx - mn
	if l > 0.5 {
		s = d / (2 - mx - mn)
	} else {
		s = d / (mx + mn)
	}
	switch mx {
	case r:
		h = (g - b) / d
		if g < b {
			h += 6
		}
	case g:
		h = (b-r)/d + 2
	default:
		h = (r-g)/d + 4
	}
	return h / 6, s, l
}

func hslToRGB(h, s, l float64) (r, g, b float64) {
	if s == 0 {
		return l, l, l
	}
	var q float64
	if l < 0.5 {
		q = l * (1 + s)
	} else {
		q = l + s - l*s
	}
	p := 2*l - q
	return hue2rgb(p, q, h+1.0/3), hue2rgb(p, q, h), hue2rgb(p, q, h-1.0/3)
}

func hue2rgb(p, q, t float64) float64 {
	t -= math.Floor(t)
	switch {
	case t < 1.0/6:
		return p + (q-p)*6*t
	case t < 0.5:
		return q
	case t < 2.0/3:
		return p + (q-p)*(2.0/3-t)*6
	}
	return p
}
