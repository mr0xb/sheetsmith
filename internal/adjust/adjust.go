// Package adjust implements per-sticker, non-destructive image adjustments.
//
// Each sticker keeps an ordered stack of Instances (like Photoshop
// adjustment layers). The original pixels are never modified; the stack is
// re-applied whenever a preview or the final print is rendered, so the
// on-screen preview and the printed sheet go through exactly the same code.
//
// Adding an adjustment: create a new file in this package with an init()
// that calls Register. The UI builds its controls from Info.Params, so no
// frontend changes are needed. Helpers:
//
//   - ChannelCurve: same curve for R, G and B (levels, brightness...). Compiled to a LUT.
//   - RGBCurves:    separate curve per channel (white balance, color balance).
//   - PerPixel:     arbitrary color function (hue/saturation, colorize...).
//   - implement Adjustment directly for spatial filters (blur, sharpen...).
package adjust

import (
	"crypto/rand"
	"encoding/hex"
	"image"

	"sheetsmith/internal/params"
	"sheetsmith/internal/registry"
)

// Info describes an adjustment to the UI.
type Info struct {
	ID       string        `json:"id"`
	Name     string        `json:"name"`
	Category string        `json:"category"` // "Light", "Color", "Effects", "Detail"
	Params   []params.Spec `json:"params"`
}

// Context carries render information an adjustment may need.
type Context struct {
	// PxPerPt is how many image pixels make up one PDF point (1/72 in) at
	// the size being rendered. Spatial filters multiply their point-based
	// radii by it so the preview and the 300-DPI print look identical.
	PxPerPt float64
}

// Adjustment modifies an image in place.
type Adjustment interface {
	Info() Info
	// Apply receives normalized values (all keys present and in range).
	Apply(img *image.NRGBA, v params.Values, ctx Context)
}

var reg = registry.New[Adjustment]("adjustment")

// Register adds an adjustment. order sets its position in the "Add" menu.
func Register(order int, a Adjustment) { reg.Register(a.Info().ID, order, a) }

// Get returns an adjustment by ID.
func Get(id string) (Adjustment, bool) { return reg.Get(id) }

// All lists adjustment infos in menu order.
func All() []Info {
	as := reg.All()
	out := make([]Info, len(as))
	for i, a := range as {
		out[i] = a.Info()
	}
	return out
}

// Instance is one adjustment in a sticker's stack.
type Instance struct {
	ID      string        `json:"id"`
	Type    string        `json:"type"`
	Enabled bool          `json:"enabled"`
	Values  params.Values `json:"values"`
}

// NewInstance creates an instance with default values.
func NewInstance(typ string) (Instance, error) {
	a, err := reg.MustGet(typ)
	if err != nil {
		return Instance{}, err
	}
	return Instance{ID: NewID(), Type: typ, Enabled: true, Values: params.Defaults(a.Info().Params)}, nil
}

// Normalize sanitizes a stack from the UI or a file: unknown types are
// dropped, values are clamped, and missing IDs are filled in.
func Normalize(stack []Instance) []Instance {
	out := make([]Instance, 0, len(stack))
	for _, in := range stack {
		a, ok := reg.Get(in.Type)
		if !ok {
			continue
		}
		if in.ID == "" {
			in.ID = NewID()
		}
		in.Values = params.Normalize(a.Info().Params, in.Values)
		out = append(out, in)
	}
	return out
}

// Clone deep-copies a stack, optionally assigning fresh instance IDs.
func Clone(stack []Instance, freshIDs bool) []Instance {
	out := make([]Instance, len(stack))
	for i, in := range stack {
		in.Values = in.Values.Clone()
		if freshIDs {
			in.ID = NewID()
		}
		out[i] = in
	}
	return out
}

// ApplyStack runs every enabled adjustment in order.
func ApplyStack(img *image.NRGBA, stack []Instance, ctx Context) {
	for _, in := range stack {
		if !in.Enabled {
			continue
		}
		a, ok := reg.Get(in.Type)
		if !ok {
			continue
		}
		a.Apply(img, params.Normalize(a.Info().Params, in.Values), ctx)
	}
}

// NewID returns a short random identifier.
func NewID() string {
	var b [6]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}
