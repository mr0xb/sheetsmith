package printing

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"sheetsmith/internal/export"
	"sheetsmith/internal/params"
	"sheetsmith/internal/userdata"
)

const mm = 72 / 25.4

func TestSettingsForAndSet(t *testing.T) {
	s := Settings{Default: params.Values{"dpi": "300", OffsetX: 2.0}}
	// A printer with nothing saved starts from the defaults (a copy).
	v := s.For("Office")
	if v["dpi"] != "300" || v[OffsetX] != 2.0 || s.Saved("Office") {
		t.Fatalf("For(Office) = %v", v)
	}
	v["dpi"] = "600"
	if s.Default["dpi"] != "300" {
		t.Fatal("For must return a copy")
	}
	s.Set("Office", params.Values{"dpi": "600", OffsetX: -1.0})
	s.Set("Photo", params.Values{"dpi": "150"})
	if got := s.For("Office"); got["dpi"] != "600" || got[OffsetX] != -1.0 || !s.Saved("Office") {
		t.Fatalf("Office = %v", got)
	}
	if got := s.For("Photo"); got["dpi"] != "150" || got[OffsetX] != nil {
		t.Fatalf("Photo = %v (must not inherit the defaults' offset once saved)", got)
	}
	// "" is the PDF viewer: it reads and writes the defaults.
	s.Set("", params.Values{"dpi": "150"})
	if s.For("")["dpi"] != "150" || s.For("Unknown")["dpi"] != "150" || s.For("Office")["dpi"] != "600" {
		t.Fatalf("defaults: %+v", s)
	}
	if s.Saved("") {
		t.Fatal(`"" is never a saved printer`)
	}
	if got := (Settings{}).For("x"); got == nil || len(got) != 0 {
		t.Fatalf("empty settings: %#v", got)
	}
}

func TestCorrectSigns(t *testing.T) {
	cases := []struct {
		name              string
		oldX, oldY        float64
		right, down       float64 // measured error
		wantX, wantY      float64
		wantErrSubstrings string
	}{
		// Printed 1.5 mm too far right and 0.8 mm too low: shift left and up.
		{"right and low", 0, 0, 1.5 * mm, 0.8 * mm, -1.5 * mm, -0.8 * mm, ""},
		// Too far left and too high: shift right and down.
		{"left and high", 0, 0, -2 * mm, -1 * mm, 2 * mm, 1 * mm, ""},
		// A second test page, printed with the first correction, refines it.
		{"refine", -1.5 * mm, -0.8 * mm, -0.25 * mm, 0.1 * mm, -1.25 * mm, -0.9 * mm, ""},
		{"zero", 1, 2, 0, 0, 1, 2, ""},
		{"too far", 30, 0, -10, 0, 0, 0, "more than the 12.7 mm"},
	}
	for _, c := range cases {
		v := params.Values{"dpi": "600", OffsetX: c.oldX, OffsetY: c.oldY}
		got, err := Correct(v, c.right, c.down)
		if c.wantErrSubstrings != "" {
			if err == nil || !strings.Contains(err.Error(), c.wantErrSubstrings) {
				t.Errorf("%s: err %v", c.name, err)
			}
			if v[OffsetX] != c.oldX {
				t.Errorf("%s: input changed", c.name)
			}
			continue
		}
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if math.Abs(got.Float(OffsetX, 99)-c.wantX) > 0.001 || math.Abs(got.Float(OffsetY, 99)-c.wantY) > 0.001 {
			t.Errorf("%s: got (%v, %v), want (%v, %v)", c.name, got[OffsetX], got[OffsetY], c.wantX, c.wantY)
		}
		if got["dpi"] != "600" {
			t.Errorf("%s: other options lost: %v", c.name, got)
		}
		if v[OffsetX] != c.oldX {
			t.Errorf("%s: input map was modified", c.name)
		}
	}
	if _, err := Correct(params.Values{}, math.NaN(), 0); err == nil {
		t.Error("NaN accepted")
	}
}

// MaxOffset must match the exporters' Shift right / Shift down limits.
func TestMaxOffsetMatchesExportSpecs(t *testing.T) {
	ex, ok := export.Get("pdf")
	if !ok {
		t.Fatal("no pdf exporter")
	}
	found := 0
	for _, s := range export.Specs(ex) {
		if s.Key == OffsetX || s.Key == OffsetY {
			found++
			if s.Min == nil || s.Max == nil || *s.Max != MaxOffset || *s.Min != -MaxOffset {
				t.Errorf("%s range %v..%v, want ±%v", s.Key, s.Min, s.Max, MaxOffset)
			}
		}
	}
	if found != 2 {
		t.Fatalf("found %d offset specs", found)
	}
}

func TestSettingsStorageAndMigration(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("SHEETSMITH_CONFIG_DIR", dir)

	// Nothing saved anywhere.
	s, err := LoadSettings()
	if err != nil || len(s.Default) != 0 || len(s.Printers) != 0 {
		t.Fatalf("fresh: %+v, %v", s, err)
	}

	// The old global print options in settings.json become the defaults.
	if err := userdata.Save("settings", map[string]any{"theme": "nord", "printValues": map[string]any{"dpi": "600", "offsetX": 3.5}}); err != nil {
		t.Fatal(err)
	}
	s, err = LoadSettings()
	if err != nil || s.Default["dpi"] != "600" || s.Default.Float(OffsetX, 0) != 3.5 {
		t.Fatalf("migrated: %+v, %v", s, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "printers.json")); !os.IsNotExist(err) {
		t.Fatal("loading alone must not write printers.json")
	}

	// Saving one printer keeps the migrated defaults for the others.
	if _, err := UpdateSettings(func(s *Settings) error {
		s.Set("Office", params.Values{"dpi": "300", OffsetX: -1.0})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	// settings.json changing later no longer matters.
	userdata.Save("settings", map[string]any{"printValues": map[string]any{"dpi": "150"}})
	s, err = LoadSettings()
	if err != nil {
		t.Fatal(err)
	}
	if s.For("Office").Float(OffsetX, 0) != -1 || s.For("Other")["dpi"] != "600" {
		t.Fatalf("after save: %+v", s)
	}

	// An error from fn saves nothing.
	if _, err := UpdateSettings(func(s *Settings) error {
		s.Set("Office", params.Values{})
		return os.ErrInvalid
	}); err == nil {
		t.Fatal("want error")
	}
	if s, _ = LoadSettings(); s.For("Office")["dpi"] != "300" {
		t.Fatalf("failed update was saved: %+v", s)
	}

	// A corrupt file is set aside, and the next save starts fresh.
	os.WriteFile(filepath.Join(dir, "printers.json"), []byte("{not json"), 0o644)
	if _, err := LoadSettings(); err == nil || !strings.Contains(err.Error(), "printers.json.bad") {
		t.Fatalf("corrupt: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "printers.json.bad")); err != nil {
		t.Fatal(err)
	}
}
