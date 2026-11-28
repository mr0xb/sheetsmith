package userdata

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestSaveLoadRoundTrip(t *testing.T) {
	t.Setenv("SHEETSMITH_CONFIG_DIR", t.TempDir())
	var missing map[string]any
	if err := LoadOrSetAside("settings", &missing); err != nil || missing != nil {
		t.Fatalf("missing file: %v, %v", missing, err)
	}
	want := map[string]any{"theme": "nord", "dockWidth": 340.0}
	if err := Save("settings", want); err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := LoadOrSetAside("settings", &got); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestLoadOrSetAsideMovesInvalidFile(t *testing.T) {
	for name, content := range map[string]string{
		"syntax": `{"theme": "nord",`, // truncated
		"type":   `["not", "an", "object"]`,
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("SHEETSMITH_CONFIG_DIR", dir)
			p := filepath.Join(dir, "settings.json")
			os.WriteFile(p, []byte(content), 0o644)

			var s map[string]any
			err := LoadOrSetAside("settings", &s)
			if err == nil || !strings.Contains(err.Error(), "settings.json.bad") {
				t.Fatalf("err = %v", err)
			}
			if s != nil {
				t.Fatalf("v changed: %v", s)
			}
			if _, err := os.Stat(p); !os.IsNotExist(err) {
				t.Fatal("invalid file still in place")
			}
			if b, _ := os.ReadFile(p + ".bad"); string(b) != content {
				t.Fatalf("set-aside copy = %q", b)
			}
		})
	}
}
