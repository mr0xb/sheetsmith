// Package params is the schema system shared by every pluggable feature
// (adjustments, layouts, exporters, sticker transforms).
//
// A feature describes its controls as a []Spec. The frontend renders a form
// from the specs automatically, and sends values back as a Values map. This
// means adding a new control is a backend-only change: declare a Spec, read
// it with Values.Float/Bool/String. No UI code required.
package params

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
)

// Kind selects which UI control renders a Spec.
// The frontend maps each Kind to a component (see frontend/src/lib/controls/registry.ts).
type Kind string

const (
	KindSlider Kind = "slider" // float with Min/Max/Step, rendered as slider + number
	KindNumber Kind = "number" // float/int input, Min/Max/Step optional
	KindLength Kind = "length" // physical length stored in PDF points (1/72 in); UI shows user's unit
	KindToggle Kind = "toggle" // bool
	KindSelect Kind = "select" // string, one of Options
	KindColor  Kind = "color"  // string, "#rrggbb"
	KindCurve  Kind = "curve"  // [][2]float64 control points in 0..1, sorted by x
	KindFile   Kind = "file"   // string path; Options list allowed extensions
)

// Option is one choice of a KindSelect spec.
type Option struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// Spec describes one control.
type Spec struct {
	Key     string   `json:"key"`
	Label   string   `json:"label"`
	Kind    Kind     `json:"kind"`
	Default any      `json:"default"`
	Min     *float64 `json:"min,omitempty"`
	Max     *float64 `json:"max,omitempty"`
	Step    float64  `json:"step,omitempty"`
	Unit    string   `json:"unit,omitempty"`  // display suffix, e.g. "%", "°"
	Group   string   `json:"group,omitempty"` // controls with the same group are shown together
	Options []Option `json:"options,omitempty"`
	Help    string   `json:"help,omitempty"`
	// ShowIf hides the control unless another control currently has one of the given values.
	ShowIf *Cond `json:"showIf,omitempty"`
}

// Cond is a visibility condition: Values[Key] is one of In.
type Cond struct {
	Key string   `json:"key"`
	In  []string `json:"in"`
}

// ---- Spec constructors: keep plugin definitions short and readable. ----

// Slider declares a float control in [min,max].
func Slider(key, label string, min, max, def, step float64) Spec {
	return Spec{Key: key, Label: label, Kind: KindSlider, Min: &min, Max: &max, Default: def, Step: step}
}

// Number declares a numeric input in [min,max].
func Number(key, label string, min, max, def, step float64) Spec {
	return Spec{Key: key, Label: label, Kind: KindNumber, Min: &min, Max: &max, Default: def, Step: step}
}

// Length declares a physical length in points, clamped to [min,max] points.
func Length(key, label string, minPt, maxPt, defPt float64) Spec {
	return Spec{Key: key, Label: label, Kind: KindLength, Min: &minPt, Max: &maxPt, Default: defPt}
}

// Toggle declares a boolean control.
func Toggle(key, label string, def bool) Spec {
	return Spec{Key: key, Label: label, Kind: KindToggle, Default: def}
}

// Select declares a choice between options; def must be one of the option values.
func Select(key, label, def string, opts ...Option) Spec {
	return Spec{Key: key, Label: label, Kind: KindSelect, Default: def, Options: opts}
}

// Color declares a "#rrggbb" color control.
func Color(key, label, def string) Spec {
	return Spec{Key: key, Label: label, Kind: KindColor, Default: def}
}

// Curve declares a tone-curve editor; the default is the identity line.
// A color tints the line in the UI ("" for neutral).
func Curve(key, label, color string) Spec {
	return Spec{Key: key, Label: label, Kind: KindCurve, Default: [][2]float64{{0, 0}, {1, 1}}, Unit: color}
}

// File declares a file chooser limited to the given extensions (no dots).
func File(key, label string, exts ...string) Spec {
	opts := make([]Option, len(exts))
	for i, e := range exts {
		opts[i] = Option{Value: e, Label: "*." + e}
	}
	return Spec{Key: key, Label: label, Kind: KindFile, Default: "", Options: opts}
}

// Opt is shorthand for an Option.
func Opt(value, label string) Option { return Option{Value: value, Label: label} }

// WithUnit, WithGroup, WithHelp return a copy of the spec with that field set.
func (s Spec) WithUnit(u string) Spec  { s.Unit = u; return s }
func (s Spec) WithGroup(g string) Spec { s.Group = g; return s }
func (s Spec) WithHelp(h string) Spec  { s.Help = h; return s }

// ShownWhen makes the control visible only when control key has one of the values.
func (s Spec) ShownWhen(key string, values ...string) Spec {
	s.ShowIf = &Cond{Key: key, In: values}
	return s
}

// Values holds control values by Spec.Key. It is what the frontend sends and
// what gets saved in project files.
type Values map[string]any

// Float reads a numeric value, tolerating the types JSON decoding produces.
func (v Values) Float(key string, def float64) float64 {
	switch x := v[key].(type) {
	case float64:
		return x
	case float32:
		return float64(x)
	case int:
		return float64(x)
	case int64:
		return float64(x)
	case json.Number:
		if f, err := x.Float64(); err == nil {
			return f
		}
	case bool:
		if x {
			return 1
		}
		return 0
	}
	return def
}

// Int reads a numeric value rounded to the nearest int.
func (v Values) Int(key string, def int) int {
	return int(math.Round(v.Float(key, float64(def))))
}

// Bool reads a boolean value.
func (v Values) Bool(key string, def bool) bool {
	if b, ok := v[key].(bool); ok {
		return b
	}
	return def
}

// String reads a string value.
func (v Values) String(key, def string) string {
	if s, ok := v[key].(string); ok {
		return s
	}
	return def
}

// Points reads a curve value as sorted control points.
func (v Values) Points(key string) [][2]float64 {
	return toPoints(v[key])
}

// Clone returns a deep copy.
func (v Values) Clone() Values {
	out := make(Values, len(v))
	for k, x := range v {
		if pts, ok := x.([][2]float64); ok {
			x = append([][2]float64(nil), pts...)
		}
		out[k] = x
	}
	return out
}

// toPoints accepts [][2]float64 or the []any-of-[]any form JSON produces,
// clamps to 0..1, sorts by x, and guarantees at least two points.
func toPoints(x any) [][2]float64 {
	var pts [][2]float64
	switch t := x.(type) {
	case [][2]float64:
		pts = append(pts, t...)
	case []any:
		for _, p := range t {
			if pair, ok := p.([]any); ok && len(pair) == 2 {
				a, ok1 := toFloat(pair[0])
				b, ok2 := toFloat(pair[1])
				if ok1 && ok2 {
					pts = append(pts, [2]float64{a, b})
				}
			}
		}
	}
	for i := range pts {
		pts[i][0] = math.Max(0, math.Min(1, pts[i][0]))
		pts[i][1] = math.Max(0, math.Min(1, pts[i][1]))
	}
	sort.Slice(pts, func(i, j int) bool { return pts[i][0] < pts[j][0] })
	if len(pts) > 32 {
		pts = pts[:32]
	}
	if len(pts) < 2 {
		return [][2]float64{{0, 0}, {1, 1}}
	}
	return pts
}

// Defaults builds a Values map from the specs' defaults.
func Defaults(specs []Spec) Values {
	out := make(Values, len(specs))
	for _, s := range specs {
		out[s.Key] = s.Default
	}
	return out
}

// Normalize returns values restricted to the given specs: unknown keys are
// dropped, missing keys get defaults, numbers are clamped, and select values
// outside the option list fall back to the default. Use it on anything that
// comes from the UI or from a project file.
func Normalize(specs []Spec, in Values) Values {
	out := make(Values, len(specs))
	for _, s := range specs {
		out[s.Key] = normalizeOne(s, in)
	}
	return out
}

func normalizeOne(s Spec, in Values) any {
	switch s.Kind {
	case KindSlider, KindNumber, KindLength:
		def, _ := toFloat(s.Default)
		f := in.Float(s.Key, def)
		if math.IsNaN(f) || math.IsInf(f, 0) {
			f = def
		}
		if s.Min != nil && f < *s.Min {
			f = *s.Min
		}
		if s.Max != nil && f > *s.Max {
			f = *s.Max
		}
		return f
	case KindToggle:
		def, _ := s.Default.(bool)
		return in.Bool(s.Key, def)
	case KindSelect:
		def, _ := s.Default.(string)
		val := in.String(s.Key, def)
		for _, o := range s.Options {
			if o.Value == val {
				return val
			}
		}
		return def
	case KindCurve:
		if _, ok := in[s.Key]; !ok {
			return toPoints(s.Default)
		}
		return toPoints(in[s.Key])
	case KindFile:
		return in.String(s.Key, "")
	case KindColor:
		def, _ := s.Default.(string)
		val := in.String(s.Key, def)
		if _, err := ParseHexColor(val); err != nil {
			return def
		}
		return val
	}
	return s.Default
}

// IsDefault reports whether values equal the specs' defaults, so callers can
// skip work for no-op adjustments.
func IsDefault(specs []Spec, v Values) bool {
	for _, s := range specs {
		if fmt.Sprint(normalizeOne(s, v)) != fmt.Sprint(normalizeOne(s, Values{})) {
			return false
		}
	}
	return true
}

func toFloat(x any) (float64, bool) {
	f := Values{"x": x}.Float("x", math.NaN())
	return f, !math.IsNaN(f)
}

// RGB is a color with 8-bit channels.
type RGB struct{ R, G, B uint8 }

// ParseHexColor parses "#rrggbb" or "#rgb".
func ParseHexColor(s string) (RGB, error) {
	var c RGB
	if len(s) == 0 || s[0] != '#' {
		return c, fmt.Errorf("color %q must start with #", s)
	}
	hex := s[1:]
	if len(hex) == 3 {
		hex = string([]byte{hex[0], hex[0], hex[1], hex[1], hex[2], hex[2]})
	}
	if len(hex) != 6 {
		return c, fmt.Errorf("color %q must be #rrggbb", s)
	}
	var v [3]uint8
	for i := 0; i < 3; i++ {
		var b uint8
		for _, ch := range hex[i*2 : i*2+2] {
			b <<= 4
			switch {
			case ch >= '0' && ch <= '9':
				b |= uint8(ch - '0')
			case ch >= 'a' && ch <= 'f':
				b |= uint8(ch-'a') + 10
			case ch >= 'A' && ch <= 'F':
				b |= uint8(ch-'A') + 10
			default:
				return c, fmt.Errorf("color %q has invalid hex digit", s)
			}
		}
		v[i] = b
	}
	return RGB{v[0], v[1], v[2]}, nil
}
