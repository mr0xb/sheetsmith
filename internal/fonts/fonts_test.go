package fonts

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/gomonobold"
	"golang.org/x/image/font/gofont/goregular"
)

func TestParseStyle(t *testing.T) {
	for _, c := range []struct {
		style  string
		weight int
		italic bool
	}{
		{"Regular", 400, false}, {"Bold", 700, false}, {"Bold Italic", 700, true},
		{"SemiBold", 600, false}, {"Extra Bold", 800, false}, {"ExtraLight Oblique", 200, true},
		{"Black", 900, false}, {"Book", 400, false}, {"Light Italic", 300, true}, {"Roman", 400, false},
	} {
		w, it := parseStyle(c.style)
		if w != c.weight || it != c.italic {
			t.Errorf("parseStyle(%q) = %d,%v want %d,%v", c.style, w, it, c.weight, c.italic)
		}
	}
}

func TestBundledFonts(t *testing.T) {
	l := New() // no system directories
	fams := l.Families()
	if len(fams) < 4 || fams[0].Name != DefaultFamily || !fams[0].Builtin {
		t.Fatalf("families = %+v", fams)
	}
	r := l.Resolve("go", true, true) // case-insensitive
	if r.Font == nil || r.Missing || r.FakeBold || r.FakeItalic {
		t.Errorf("Go Bold Italic: %+v", r)
	}
	// Go Smallcaps has no bold face: the regular one is used, bold synthesized.
	if r := l.Resolve("Go Smallcaps", true, false); r.Font == nil || !r.FakeBold || r.FakeItalic {
		t.Errorf("Go Smallcaps bold: %+v", r)
	}
	if r := l.Resolve("", false, false); r.Family != DefaultFamily || r.Missing {
		t.Errorf("empty family: %+v", r)
	}
}

func TestScanDirectoryAndFallback(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "truetype", "go")
	os.MkdirAll(sub, 0o755)
	write := func(name string, b []byte) string {
		p := filepath.Join(sub, name)
		if err := os.WriteFile(p, b, 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	mono := write("GoMono.TTF", gomono.TTF) // extension case doesn't matter
	write("GoMonoBold.ttf", gomonobold.TTF)
	write("broken.ttf", []byte("not a font"))
	write("readme.txt", []byte("hello"))

	// Only Go Regular is bundled here, so Go Mono must come from the scan.
	builtin := []*Face{}
	for _, b := range [][]byte{goregular.TTF} {
		fs := faceFromBytes(t, b)
		builtin = append(builtin, fs)
	}
	l := newLibrary(builtin, []string{dir, filepath.Join(dir, "missing-dir"), dir})
	var monoFam *Family
	for _, f := range l.Families() {
		if f.Name == "Go Mono" {
			monoFam = &f
		}
	}
	if monoFam == nil || monoFam.Builtin || len(monoFam.Styles) != 2 {
		t.Fatalf("Go Mono not found from disk: %+v (all: %+v)", monoFam, l.Families())
	}
	if !l.Has("go mono") || l.Has("Comic Sans MS") {
		t.Error("Has is wrong")
	}
	if r := l.Resolve("Go Mono", true, false); r.Font == nil || r.Missing || r.FakeBold || r.Family != "Go Mono" {
		t.Errorf("Go Mono bold: %+v", r)
	}

	// A family that isn't installed falls back to the default.
	if r := l.Resolve("Comic Sans MS", false, false); r.Font == nil || !r.Missing || r.Family != DefaultFamily {
		t.Errorf("missing family: %+v", r)
	}
	// A font file that disappears after the scan also falls back.
	l2 := newLibrary(builtin, []string{dir})
	l2.Families()
	os.Remove(mono)
	os.Remove(filepath.Join(sub, "GoMonoBold.ttf"))
	if r := l2.Resolve("Go Mono", false, false); r.Font == nil || !r.Missing || r.Family != DefaultFamily {
		t.Errorf("deleted font file: %+v", r)
	}
	if fb := l.Fallbacks(false, false); len(fb) == 0 {
		t.Error("no fallback fonts (the default family should always be one)")
	}
}

func faceFromBytes(t *testing.T, b []byte) *Face {
	t.Helper()
	dir := t.TempDir()
	p := filepath.Join(dir, "f.ttf")
	os.WriteFile(p, b, 0o644)
	fs := readFile(p)
	if len(fs) != 1 {
		t.Fatalf("readFile: %d faces", len(fs))
	}
	fs[0].Path, fs[0].data = "", b
	return fs[0]
}
