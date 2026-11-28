package adjust

import (
	"math"
	"sort"

	"sheetsmith/internal/params"
)

func init() {
	Register(25, RGBCurves(Info{
		ID: "curves", Name: "Curves", Category: "Light",
		Params: []params.Spec{
			params.Select("channel", "Channel", "rgb",
				params.Opt("rgb", "RGB"), params.Opt("r", "Red"), params.Opt("g", "Green"), params.Opt("b", "Blue")),
			params.Curve("rgb", "RGB curve", "").ShownWhen("channel", "rgb"),
			params.Curve("r", "Red curve", "#e5534b").ShownWhen("channel", "r"),
			params.Curve("g", "Green curve", "#3fb950").ShownWhen("channel", "g"),
			params.Curve("b", "Blue curve", "#3b8eea").ShownWhen("channel", "b"),
		},
	}, func(v params.Values) (Curve, Curve, Curve) {
		master := monotoneCurve(v.Points("rgb"))
		ch := func(key string) Curve {
			c := monotoneCurve(v.Points(key))
			return func(x float64) float64 { return master(c(x)) } // channel first, then composite
		}
		return ch("r"), ch("g"), ch("b")
	}))
}

// monotoneCurve interpolates sorted control points with a monotone cubic
// (Fritsch–Carlson), which never overshoots between points, the way
// photo editors' curves behave.
func monotoneCurve(pts [][2]float64) Curve {
	n := len(pts)
	if n < 2 {
		return func(x float64) float64 { return x }
	}
	xs, ys := make([]float64, n), make([]float64, n)
	for i, p := range pts {
		xs[i], ys[i] = p[0], p[1]
	}
	d := make([]float64, n-1) // secant slopes
	for i := 0; i < n-1; i++ {
		if dx := xs[i+1] - xs[i]; dx > 0 {
			d[i] = (ys[i+1] - ys[i]) / dx
		}
	}
	m := make([]float64, n) // tangents
	m[0], m[n-1] = d[0], d[n-2]
	for i := 1; i < n-1; i++ {
		if d[i-1]*d[i] <= 0 {
			m[i] = 0
		} else {
			m[i] = (d[i-1] + d[i]) / 2
		}
	}
	for i := 0; i < n-1; i++ {
		if d[i] == 0 {
			m[i], m[i+1] = 0, 0
			continue
		}
		a, b := m[i]/d[i], m[i+1]/d[i]
		if s := a*a + b*b; s > 9 {
			t := 3 / math.Sqrt(s)
			m[i], m[i+1] = t*a*d[i], t*b*d[i]
		}
	}
	return func(x float64) float64 {
		if x <= xs[0] {
			return ys[0]
		}
		if x >= xs[n-1] {
			return ys[n-1]
		}
		i := sort.SearchFloat64s(xs, x) - 1
		if i < 0 {
			i = 0
		}
		h := xs[i+1] - xs[i]
		if h <= 0 {
			return ys[i]
		}
		t := (x - xs[i]) / h
		t2, t3 := t*t, t*t*t
		return (2*t3-3*t2+1)*ys[i] + (t3-2*t2+t)*h*m[i] + (-2*t3+3*t2)*ys[i+1] + (t3-t2)*h*m[i+1]
	}
}
