// Package presets manages saved adjustment stacks ("looks") that can be
// applied to any sticker: a few built-ins plus the user's own.
package presets

import (
	"errors"
	"sort"
	"strings"
	"sync"

	"sheetsmith/internal/adjust"
	"sheetsmith/internal/params"
	"sheetsmith/internal/userdata"
)

// Preset is a named adjustment stack.
type Preset struct {
	Name        string            `json:"name"`
	Builtin     bool              `json:"builtin,omitempty"`
	Adjustments []adjust.Instance `json:"adjustments"`
}

const file = "presets"

var mu sync.Mutex

func inst(typ string, v params.Values) adjust.Instance {
	return adjust.Instance{Type: typ, Enabled: true, Values: v}
}

// Built-ins: good starting points, built only from registered adjustments.
func builtins() []Preset {
	return []Preset{
		{Name: "Pop", Adjustments: []adjust.Instance{
			inst("auto-levels", nil), inst("vibrance", params.Values{"vibrance": 60.0}),
			inst("brightness-contrast", params.Values{"contrast": 20.0}),
		}},
		{Name: "Vintage", Adjustments: []adjust.Instance{
			inst("curves", params.Values{"rgb": [][2]float64{{0, 0.08}, {0.5, 0.52}, {1, 0.92}}}),
			inst("white-balance", params.Values{"temperature": 35.0}),
			inst("hue-saturation", params.Values{"saturation": -25.0}),
			inst("grain", params.Values{"amount": 20.0}), inst("vignette", params.Values{"amount": -35.0}),
		}},
		{Name: "Black & White Punch", Adjustments: []adjust.Instance{
			inst("black-white", nil), inst("auto-levels", nil), inst("clarity", params.Values{"amount": 40.0}),
		}},
		{Name: "Comic Dots", Adjustments: []adjust.Instance{
			inst("vibrance", params.Values{"vibrance": 50.0}), inst("halftone", params.Values{"style": "color", "size": 3.0}),
		}},
		{Name: "Stencil", Adjustments: []adjust.Instance{
			inst("remove-background", nil), inst("threshold", params.Values{"stencil": true}),
		}},
		{Name: "Clean Cut-out", Adjustments: []adjust.Instance{
			inst("remove-background", nil), inst("auto-levels", nil), inst("sharpen", nil),
		}},
	}
}

func loadUser() []Preset {
	var ps []Preset
	_ = userdata.Load(file, &ps)
	return ps
}

// List returns built-in presets followed by the user's, sorted by name.
func List() []Preset {
	mu.Lock()
	defer mu.Unlock()
	out := builtins()
	for i := range out {
		out[i].Builtin = true
		out[i].Adjustments = adjust.Normalize(out[i].Adjustments)
	}
	user := loadUser()
	sort.Slice(user, func(i, j int) bool { return strings.ToLower(user[i].Name) < strings.ToLower(user[j].Name) })
	for _, p := range user {
		p.Adjustments = adjust.Normalize(p.Adjustments)
		out = append(out, p)
	}
	return out
}

// Get returns a preset's stack with fresh instance IDs, ready to apply.
func Get(name string) ([]adjust.Instance, error) {
	for _, p := range List() {
		if p.Name == name {
			return adjust.Clone(p.Adjustments, true), nil
		}
	}
	return nil, errors.New("preset not found")
}

// Save stores (or replaces) a user preset.
func Save(name string, stack []adjust.Instance) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return errors.New("give the preset a name")
	}
	for _, b := range builtins() {
		if strings.EqualFold(b.Name, name) {
			return errors.New("that name is used by a built-in preset")
		}
	}
	mu.Lock()
	defer mu.Unlock()
	user := loadUser()
	p := Preset{Name: name, Adjustments: adjust.Clone(adjust.Normalize(stack), true)}
	replaced := false
	for i := range user {
		if strings.EqualFold(user[i].Name, name) {
			user[i], replaced = p, true
		}
	}
	if !replaced {
		user = append(user, p)
	}
	return userdata.Save(file, user)
}

// Delete removes a user preset.
func Delete(name string) error {
	mu.Lock()
	defer mu.Unlock()
	user := loadUser()
	kept := user[:0]
	for _, p := range user {
		if p.Name != name {
			kept = append(kept, p)
		}
	}
	return userdata.Save(file, kept)
}
