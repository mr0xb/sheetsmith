package presets

import (
	"testing"

	"sheetsmith/internal/adjust"
	"sheetsmith/internal/params"
)

func TestPresets(t *testing.T) {
	t.Setenv("SHEETSMITH_CONFIG_DIR", t.TempDir())
	for _, p := range List() {
		if len(p.Adjustments) == 0 {
			t.Errorf("built-in %q lost its adjustments (unknown type?)", p.Name)
		}
	}
	bc, _ := adjust.NewInstance("brightness-contrast")
	bc.Values["brightness"] = 30.0
	if err := Save("Mine", []adjust.Instance{bc}); err != nil {
		t.Fatal(err)
	}
	if err := Save("pop", nil); err == nil {
		t.Fatal("should refuse a built-in's name")
	}
	stack, err := Get("Mine")
	if err != nil || len(stack) != 1 || stack[0].ID == bc.ID || params.Values(stack[0].Values).Float("brightness", 0) != 30 {
		t.Fatalf("get: %v %+v", err, stack)
	}
	if err := Delete("Mine"); err != nil {
		t.Fatal(err)
	}
	if _, err := Get("Mine"); err == nil {
		t.Fatal("deleted preset still there")
	}
}
