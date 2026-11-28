package printing

import (
	"fmt"
	"math"
	"sync"

	"sheetsmith/internal/applog"
	"sheetsmith/internal/params"
	"sheetsmith/internal/userdata"
)

// Settings are the print options (the PDF exporter's values: resolution,
// marks, alignment offsets...) remembered for each printer, so switching
// printers in the Print dialog switches to that printer's options and its
// own alignment correction. They live in printers.json in the config
// directory, next to settings.json.
type Settings struct {
	// Default is used for printers with nothing saved yet, and when there
	// is no printer to choose (printing through the PDF viewer). It starts
	// as the single set of print options older versions kept in
	// settings.json ("printValues").
	Default params.Values `json:"default"`
	// Printers holds each printer's own options, by CUPS printer name.
	Printers map[string]params.Values `json:"printers"`
}

// Alignment offset keys in the exporter's values (see export.commonSpecs).
const (
	OffsetX = "offsetX"
	OffsetY = "offsetY"
	// MaxOffset is the largest alignment offset in points (½ in), the
	// limit of the exporters' Shift right / Shift down options.
	MaxOffset = 36.0
)

// For returns a copy of the options for a printer: its own if saved,
// otherwise the defaults. printer "" means no printer (the PDF viewer).
func (s Settings) For(printer string) params.Values {
	if v, ok := s.Printers[printer]; ok && printer != "" {
		return v.Clone()
	}
	if s.Default == nil {
		return params.Values{}
	}
	return s.Default.Clone()
}

// Saved reports whether a printer has its own options.
func (s Settings) Saved(printer string) bool {
	_, ok := s.Printers[printer]
	return ok && printer != ""
}

// Set stores a printer's options (printer "" sets the defaults).
func (s *Settings) Set(printer string, v params.Values) {
	if printer == "" {
		s.Default = v.Clone()
		return
	}
	if s.Printers == nil {
		s.Printers = map[string]params.Values{}
	}
	s.Printers[printer] = v.Clone()
}

// Correct applies a test-page measurement to a set of options. right and
// down are how far the print landed from where it should be, in points
// (positive = too far right / too low), as measured on a test page printed
// with v's offsets. The new offsets move the print back by that much.
// Corrections beyond MaxOffset are refused rather than clipped, since a
// clipped correction would leave the print off-center without saying so.
func Correct(v params.Values, right, down float64) (params.Values, error) {
	if math.IsNaN(right) || math.IsNaN(down) || math.IsInf(right, 0) || math.IsInf(down, 0) {
		return v, fmt.Errorf("enter the measurements as numbers")
	}
	out := v.Clone()
	x := round(v.Float(OffsetX, 0) - right)
	y := round(v.Float(OffsetY, 0) - down)
	if math.Abs(x) > MaxOffset+1e-6 || math.Abs(y) > MaxOffset+1e-6 {
		return v, fmt.Errorf("That needs Shift right %.1f mm, Shift down %.1f mm: more than the %.1f mm the alignment offset allows. Check that the paper is loaded straight and the page printed at 100%%, then measure again.",
			x/72*25.4, y/72*25.4, MaxOffset/72*25.4)
	}
	out[OffsetX], out[OffsetY] = x, y
	return out, nil
}

// round keeps offsets to 1/1000 pt, so repeated corrections don't build up
// floating-point noise in printers.json.
func round(pt float64) float64 { return math.Round(pt*1000) / 1000 }

// ---- storage ----

const settingsFile = "printers"

var settingsMu sync.Mutex

// LoadSettings reads printers.json. Before it exists, the defaults come
// from the global print options in settings.json (printValues), so
// upgrading keeps what the user had set. If printers.json is invalid it is
// set aside (printers.json.bad) and the error says so.
func LoadSettings() (Settings, error) {
	settingsMu.Lock()
	defer settingsMu.Unlock()
	return loadSettings()
}

func loadSettings() (Settings, error) {
	var saved *Settings
	if err := userdata.LoadOrSetAside(settingsFile, &saved); err != nil {
		applog.Warnf("print settings: %v", err)
		return migrate(), err
	}
	if saved == nil {
		return migrate(), nil
	}
	return *saved, nil
}

// migrate builds the first Settings from settings.json's printValues.
func migrate() Settings {
	var legacy struct {
		PrintValues params.Values `json:"printValues"`
	}
	if err := userdata.Load("settings", &legacy); err != nil {
		applog.Debugf("print settings: no print options to migrate: %v", err)
	}
	if len(legacy.PrintValues) > 0 {
		applog.Infof("print settings: starting from the print options in settings.json")
	}
	return Settings{Default: legacy.PrintValues}
}

// UpdateSettings loads the settings, lets fn change them, and saves them.
// Calls are serialized, so concurrent updates don't lose each other's changes.
func UpdateSettings(fn func(*Settings) error) (Settings, error) {
	settingsMu.Lock()
	defer settingsMu.Unlock()
	s, _ := loadSettings() // a bad file was set aside; start from the migrated defaults
	if err := fn(&s); err != nil {
		return s, err
	}
	if err := userdata.Save(settingsFile, s); err != nil {
		applog.Errorf("print settings: save failed: %v", err)
		return s, err
	}
	return s, nil
}
