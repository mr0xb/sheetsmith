// Package themes loads the UI color themes from JSON files in the config
// directory (~/.config/sheetsmith/themes on Linux). The built-in themes ship
// embedded in the binary and are written there when their file is missing,
// so users can edit them or add their own next to them.
//
// A theme file is named <id>.json:
//
//	{
//	  "name": "Nord",
//	  "note": "nordtheme.com",
//	  "colorScheme": "dark",
//	  "colors": { "bg-app": "#2b303b", "accent": "#88c0d0", ... }
//	}
//
// Each color becomes the CSS variable --<key> (see Tokens). Missing colors
// fall back to the built-in Dark or Light theme, picked by colorScheme, so a
// theme only needs the colors it changes.
package themes

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"sheetsmith/internal/userdata"
)

//go:embed defaults/*.json
var defaultFiles embed.FS

// Theme is one color theme, as sent to the frontend.
type Theme struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Note        string            `json:"note,omitempty"`
	ColorScheme string            `json:"colorScheme"`
	Colors      map[string]string `json:"colors"`
	// Builtin is true for the themes that ship with the app.
	Builtin bool `json:"builtin"`
}

// Result is what Load returns: the usable themes plus a message for each
// file that was skipped or only partly used.
type Result struct {
	Themes   []Theme  `json:"themes"`
	Problems []string `json:"problems"`
	Dir      string   `json:"dir"`
}

// file is the on-disk shape of a theme.
type file struct {
	Name        string            `json:"name"`
	Note        string            `json:"note,omitempty"`
	ColorScheme string            `json:"colorScheme"`
	Colors      map[string]string `json:"colors"`
}

// BuiltinOrder lists the built-in themes in the order Settings shows them.
// User themes follow, sorted by name.
var BuiltinOrder = []string{"dark", "light", "nord", "dracula", "challenger-deep"}

// Tokens are the color keys the UI uses (CSS variables without the "--").
var Tokens = []string{
	"bg-app", "bg-chrome", "bg-panel", "bg-panel-head", "bg-input", "bg-hover", "bg-active",
	"bg-pasteboard", "bg-menu", "border", "border-strong", "text", "text-dim", "text-faint",
	"accent", "accent-hover", "accent-soft", "accent-text", "danger", "warning", "success",
	"cell-empty", "cell-line", "page-shadow", "menu-shadow", "close-hover", "slider-track",
}

// reservedIDs can't be used by theme files: "system" is the Settings choice
// that follows the desktop between Dark and Light.
var reservedIDs = map[string]bool{"system": true}

var idPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)

// Dir returns the themes folder.
func Dir() (string, error) {
	d, err := userdata.Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(d, "themes"), nil
}

// Load writes any missing built-in theme files, then reads every *.json in
// the themes folder. It never fails outright: if the folder can't be used,
// the embedded built-in themes are returned with a problem saying why.
func Load() Result {
	builtins, err := Builtins()
	if err != nil {
		// The embedded files are part of the build, so this is a bug.
		panic(fmt.Sprintf("themes: embedded defaults: %v", err))
	}
	dir, err := Dir()
	if err != nil {
		return Result{Themes: builtins, Problems: []string{fmt.Sprintf("themes folder unavailable (%v); using the built-in themes", err)}}
	}
	res := Result{Dir: dir, Problems: []string{}}
	if err := WriteDefaults(dir); err != nil {
		res.Problems = append(res.Problems, fmt.Sprintf("couldn't write the built-in theme files: %v", err))
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		res.Themes = builtins
		res.Problems = append(res.Problems, fmt.Sprintf("couldn't read %s (%v); using the built-in themes", dir, err))
		return res
	}
	base := map[string]Theme{}
	for _, t := range builtins {
		base[t.ID] = t
	}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.EqualFold(filepath.Ext(name), ".json") {
			continue
		}
		id := strings.TrimSuffix(name, filepath.Ext(name))
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			res.Problems = append(res.Problems, fmt.Sprintf("%s: %v", name, err))
			continue
		}
		t, warns, err := Parse(id, b, base)
		for _, w := range warns {
			res.Problems = append(res.Problems, name+": "+w)
		}
		if err != nil {
			res.Problems = append(res.Problems, fmt.Sprintf("%s: skipped: %v", name, err))
			continue
		}
		res.Themes = append(res.Themes, t)
	}
	// A built-in whose file was skipped (e.g. a bad edit) stays available.
	for _, b := range builtins {
		if !slices.ContainsFunc(res.Themes, func(t Theme) bool { return t.ID == b.ID }) {
			res.Themes = append(res.Themes, b)
		}
	}
	sortThemes(res.Themes)
	return res
}

// WriteDefaults writes each built-in theme to dir unless a file with that
// name already exists (it may have been edited, so it is never replaced).
func WriteDefaults(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	ents, err := defaultFiles.ReadDir("defaults")
	if err != nil {
		return err
	}
	var errs []error
	for _, e := range ents {
		p := filepath.Join(dir, e.Name())
		if _, err := os.Stat(p); err == nil || !errors.Is(err, fs.ErrNotExist) {
			continue
		}
		b, err := defaultFiles.ReadFile("defaults/" + e.Name())
		if err == nil {
			err = os.WriteFile(p, b, 0o644)
		}
		if err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// Builtins returns the embedded built-in themes, in BuiltinOrder.
func Builtins() ([]Theme, error) {
	var out []Theme
	for _, id := range BuiltinOrder {
		b, err := defaultFiles.ReadFile("defaults/" + id + ".json")
		if err != nil {
			return nil, err
		}
		t, warns, err := Parse(id, b, nil)
		if err != nil || len(warns) > 0 {
			return nil, fmt.Errorf("%s: %v %v", id, err, warns)
		}
		t.Builtin = true
		out = append(out, t)
	}
	return out, nil
}

// Parse decodes a theme file. Colors it leaves out are taken from base's
// "dark" or "light" theme (matching its colorScheme) when base is given;
// with a nil base every token is required. warns lists ignored keys.
func Parse(id string, b []byte, base map[string]Theme) (t Theme, warns []string, err error) {
	if !idPattern.MatchString(id) || reservedIDs[id] {
		return t, nil, fmt.Errorf("file name must be lowercase letters, digits, - or _ (and not %q)", "system")
	}
	var f file
	if err := json.Unmarshal(b, &f); err != nil {
		return t, nil, fmt.Errorf("invalid JSON: %v", err)
	}
	switch f.ColorScheme {
	case "dark", "light":
	case "":
		f.ColorScheme = "dark"
	default:
		return t, nil, fmt.Errorf(`colorScheme must be "dark" or "light", not %q`, f.ColorScheme)
	}
	if strings.TrimSpace(f.Name) == "" {
		f.Name = id
	}
	t = Theme{ID: id, Name: strings.TrimSpace(f.Name), Note: strings.TrimSpace(f.Note), ColorScheme: f.ColorScheme, Colors: map[string]string{}}
	if bt, ok := base[id]; ok && bt.Builtin {
		t.Builtin = true
	}
	known := map[string]bool{}
	for _, k := range Tokens {
		known[k] = true
	}
	var unknown []string
	for k, v := range f.Colors {
		if !known[k] {
			unknown = append(unknown, k)
			continue
		}
		v = strings.TrimSpace(v)
		if err := checkValue(v); err != nil {
			warns = append(warns, fmt.Sprintf("%q ignored: %v", k, err))
			continue
		}
		t.Colors[k] = v
	}
	if len(unknown) > 0 {
		slices.Sort(unknown)
		warns = append(warns, "unknown colors ignored: "+strings.Join(unknown, ", "))
	}
	var missing []string
	for _, k := range Tokens {
		if _, ok := t.Colors[k]; ok {
			continue
		}
		if fb, ok := base[f.ColorScheme]; ok {
			t.Colors[k] = fb.Colors[k]
		} else {
			missing = append(missing, k)
		}
	}
	if len(missing) > 0 {
		return Theme{}, warns, fmt.Errorf("missing colors: %s", strings.Join(missing, ", "))
	}
	return t, warns, nil
}

// checkValue rejects values that could break out of the CSS declaration
// they are placed in. Anything else is left to the browser to interpret.
func checkValue(v string) error {
	if v == "" {
		return errors.New("empty value")
	}
	if len(v) > 200 {
		return errors.New("value too long")
	}
	if strings.ContainsAny(v, ";{}<>\\\"'\n\r") || strings.Contains(v, "/*") {
		return errors.New(`value can't contain ; { } < > \ quotes, comments or line breaks`)
	}
	if strings.Contains(strings.ToLower(v), "url(") {
		return errors.New("url() isn't allowed")
	}
	return nil
}

func sortThemes(ts []Theme) {
	rank := func(id string) int {
		if i := slices.Index(BuiltinOrder, id); i >= 0 {
			return i
		}
		return len(BuiltinOrder)
	}
	slices.SortStableFunc(ts, func(a, b Theme) int {
		if ra, rb := rank(a.ID), rank(b.ID); ra != rb {
			return ra - rb
		}
		if c := strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)); c != 0 {
			return c
		}
		return strings.Compare(a.ID, b.ID)
	})
}
