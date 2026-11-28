// Package userdata stores small per-user JSON files (UI settings, presets,
// saved label templates) in the OS config directory, e.g. ~/.config/sheetsmith
// on Linux.
package userdata

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// Dir returns the storage directory. SHEETSMITH_CONFIG_DIR overrides it (tests).
func Dir() (string, error) {
	if d := os.Getenv("SHEETSMITH_CONFIG_DIR"); d != "" {
		return d, nil
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "sheetsmith"), nil
}

// Load reads name.json into v. A missing file leaves v unchanged.
func Load(name string, v any) error {
	dir, err := Dir()
	if err != nil {
		return err
	}
	b, err := os.ReadFile(filepath.Join(dir, name+".json"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

// LoadOrSetAside reads name.json into v like Load. If the file exists but
// isn't valid JSON for v (for example after a bad hand edit), it is renamed
// to name.json.bad so a fresh file can be saved, and the error says where
// the old one went. v is left unchanged in that case.
func LoadOrSetAside(name string, v any) error {
	err := Load(name, v)
	var syntax *json.SyntaxError
	var typ *json.UnmarshalTypeError
	if !errors.As(err, &syntax) && !errors.As(err, &typ) {
		return err
	}
	dir, dirErr := Dir()
	if dirErr != nil {
		return err
	}
	p := filepath.Join(dir, name+".json")
	if mvErr := os.Rename(p, p+".bad"); mvErr != nil {
		return fmt.Errorf("%s.json is not valid (%v), and setting it aside failed: %w", name, err, mvErr)
	}
	return fmt.Errorf("%s.json is not valid (%v); moved it to %s.json.bad and started fresh", name, err, name)
}

// Save writes v to name.json atomically.
func Save(name string, v any) error {
	dir, err := Dir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	p := filepath.Join(dir, name+".json")
	if err := os.WriteFile(p+".tmp", b, 0o644); err != nil {
		return err
	}
	return os.Rename(p+".tmp", p)
}
