package themes

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func ids(ts []Theme) string {
	var s []string
	for _, t := range ts {
		s = append(s, t.ID)
	}
	return strings.Join(s, ",")
}

func TestBuiltinsAreComplete(t *testing.T) {
	bs, err := Builtins()
	if err != nil {
		t.Fatal(err)
	}
	if got := ids(bs); got != strings.Join(BuiltinOrder, ",") {
		t.Fatalf("builtins = %s", got)
	}
	for _, b := range bs {
		if len(b.Colors) != len(Tokens) || !b.Builtin {
			t.Errorf("%s: %d colors, builtin=%v", b.ID, len(b.Colors), b.Builtin)
		}
	}
}

func TestLoadWritesDefaultsOnce(t *testing.T) {
	cfg := t.TempDir()
	t.Setenv("SHEETSMITH_CONFIG_DIR", cfg)
	res := Load()
	if len(res.Problems) != 0 {
		t.Fatalf("problems: %v", res.Problems)
	}
	if got := ids(res.Themes); got != strings.Join(BuiltinOrder, ",") {
		t.Fatalf("themes = %s", got)
	}
	dir := filepath.Join(cfg, "themes")
	if res.Dir != dir {
		t.Fatalf("dir = %s", res.Dir)
	}
	// An edited built-in is kept, not overwritten on the next load.
	p := filepath.Join(dir, "nord.json")
	os.WriteFile(p, []byte(`{"name":"My Nord","colorScheme":"dark","colors":{"accent":"#ff0000"}}`), 0o644)
	res = Load()
	var nord Theme
	for _, th := range res.Themes {
		if th.ID == "nord" {
			nord = th
		}
	}
	if nord.Name != "My Nord" || nord.Colors["accent"] != "#ff0000" || !nord.Builtin {
		t.Fatalf("nord = %+v", nord)
	}
	if b, _ := os.ReadFile(p); !strings.Contains(string(b), "My Nord") {
		t.Fatal("edited file was replaced")
	}
	// A deleted built-in comes back.
	os.Remove(filepath.Join(dir, "light.json"))
	Load()
	if _, err := os.Stat(filepath.Join(dir, "light.json")); err != nil {
		t.Fatal("light.json not rewritten")
	}
}

func TestUserThemesAndProblems(t *testing.T) {
	cfg := t.TempDir()
	t.Setenv("SHEETSMITH_CONFIG_DIR", cfg)
	dir := filepath.Join(cfg, "themes")
	os.MkdirAll(dir, 0o755)
	write := func(name, s string) { os.WriteFile(filepath.Join(dir, name), []byte(s), 0o644) }
	write("solar.json", `{"name":"Solar","colorScheme":"light","colors":{"accent":"#b58900","bogus":"#000","text":"red; } body { x: y"}}`)
	write("aaa.json", `{"name":"Aardvark","colors":{}}`)
	write("broken.json", `{"name":`)
	write("System.json", `{}`)
	write("system.json", `{}`)
	write("readme.txt", `not a theme`)
	// A bad edit to a built-in falls back to the embedded copy.
	write("dracula.json", `{"colorScheme":"purple"}`)

	res := Load()
	if got, want := ids(res.Themes), strings.Join(BuiltinOrder, ",")+",aaa,solar"; got != want {
		t.Fatalf("themes = %s, want %s", got, want)
	}
	var solar, aaa Theme
	for _, th := range res.Themes {
		switch th.ID {
		case "solar":
			solar = th
		case "aaa":
			aaa = th
		}
	}
	light, _ := Builtins()
	if solar.Colors["accent"] != "#b58900" || solar.Colors["text"] != light[1].Colors["text"] || solar.Builtin {
		t.Fatalf("solar = %+v", solar)
	}
	if aaa.ColorScheme != "dark" || aaa.Colors["bg-app"] != light[0].Colors["bg-app"] {
		t.Fatalf("aaa = %+v", aaa)
	}
	all := strings.Join(res.Problems, "\n")
	for _, want := range []string{"broken.json: skipped", "System.json: skipped", "system.json: skipped", "dracula.json: skipped", "solar.json: unknown colors ignored: bogus", `solar.json: "text" ignored`} {
		if !strings.Contains(all, want) {
			t.Errorf("problems missing %q:\n%s", want, all)
		}
	}
	if strings.Contains(all, "readme") {
		t.Errorf("non-JSON file reported: %s", all)
	}
}

func TestCheckValue(t *testing.T) {
	for _, ok := range []string{"#fff", "rgba(0, 0, 0, 0.5)", "0 2px 14px rgba(0,0,0,.6)", "hsl(200 50% 40%)", "transparent"} {
		if err := checkValue(ok); err != nil {
			t.Errorf("%q: %v", ok, err)
		}
	}
	for _, bad := range []string{"", "red;", "red}", "</style>", "url(x)", "a /* b", "\"x\"", "a\nb"} {
		if checkValue(bad) == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}
