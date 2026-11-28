// Package fonts finds the fonts text stickers can use: the Go fonts bundled
// with the app, plus the fonts installed on the system, grouped by family.
//
// Projects store a font by family name, so they keep working when they move
// to a machine without that font: Resolve falls back to the bundled Go font
// (and reports that it did), and per-character fallbacks cover glyphs the
// chosen font lacks.
package fonts

import (
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"

	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/gobolditalic"
	"golang.org/x/image/font/gofont/goitalic"
	"golang.org/x/image/font/gofont/gomedium"
	"golang.org/x/image/font/gofont/gomediumitalic"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/gomonobold"
	"golang.org/x/image/font/gofont/gomonobolditalic"
	"golang.org/x/image/font/gofont/gomonoitalic"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/gofont/gosmallcaps"
	"golang.org/x/image/font/gofont/gosmallcapsitalic"
	"golang.org/x/image/font/sfnt"

	"sheetsmith/internal/applog"
)

// DefaultFamily is the bundled font used when none is chosen or the chosen
// one isn't installed.
const DefaultFamily = "Go"

// Face is one font file (or one font in a collection).
type Face struct {
	Family string `json:"family"`
	Style  string `json:"style"`  // e.g. "Bold Italic"
	Weight int    `json:"weight"` // 100..900, from the style name
	Italic bool   `json:"italic"`
	// Stretched is true for condensed/expanded widths.
	Stretched bool   `json:"stretched,omitempty"`
	Path      string `json:"path,omitempty"`  // "" for bundled fonts
	Index     int    `json:"index,omitempty"` // font number within a .ttc/.otc collection
	data      []byte // bundled font bytes
}

// Family is what the font picker lists.
type Family struct {
	Name    string   `json:"name"`
	Builtin bool     `json:"builtin"`
	Styles  []string `json:"styles"`
}

// Resolved is the font to draw with.
type Resolved struct {
	Font   *sfnt.Font
	Family string // the family actually used
	// Missing is true when the requested family isn't available and the
	// default was used instead.
	Missing bool
	// FakeBold / FakeItalic ask the renderer to synthesize the style
	// because the family has no such face.
	FakeBold, FakeItalic bool
}

// Library is a set of fonts. It scans its directories once, on first use.
type Library struct {
	dirs     []string
	builtin  []*Face
	scanOnce sync.Once
	byFamily map[string][]*Face // lower-cased family name -> faces
	families []Family

	mu     sync.Mutex
	parsed map[*Face]*sfnt.Font
	failed map[*Face]bool
}

// New creates a library of the bundled fonts plus every font found under dirs.
func New(dirs ...string) *Library { return newLibrary(bundled(), dirs) }

// newLibrary needs at least one built-in face (the last-resort fallback).
func newLibrary(builtin []*Face, dirs []string) *Library {
	return &Library{dirs: dirs, builtin: builtin, parsed: map[*Face]*sfnt.Font{}, failed: map[*Face]bool{}}
}

var (
	defaultOnce sync.Once
	defaultLib  *Library
)

// Default is the library of bundled and system fonts (SystemDirs).
func Default() *Library {
	defaultOnce.Do(func() { defaultLib = New(SystemDirs()...) })
	return defaultLib
}

// SystemDirs lists the standard font directories for this OS.
func SystemDirs() []string {
	home, _ := os.UserHomeDir()
	var dirs []string
	switch runtime.GOOS {
	case "windows":
		windir := os.Getenv("WINDIR")
		if windir == "" {
			windir = `C:\Windows`
		}
		dirs = append(dirs, filepath.Join(windir, "Fonts"))
		if la := os.Getenv("LOCALAPPDATA"); la != "" {
			dirs = append(dirs, filepath.Join(la, "Microsoft", "Windows", "Fonts"))
		}
	case "darwin":
		dirs = append(dirs, "/System/Library/Fonts", "/Library/Fonts")
		if home != "" {
			dirs = append(dirs, filepath.Join(home, "Library", "Fonts"))
		}
	default:
		if home != "" {
			dirs = append(dirs, filepath.Join(home, ".local", "share", "fonts"), filepath.Join(home, ".fonts"))
		}
		if x := os.Getenv("XDG_DATA_HOME"); x != "" {
			dirs = append(dirs, filepath.Join(x, "fonts"))
		}
		xdg := os.Getenv("XDG_DATA_DIRS")
		if xdg == "" {
			xdg = "/usr/local/share:/usr/share"
		}
		for _, d := range filepath.SplitList(xdg) {
			dirs = append(dirs, filepath.Join(d, "fonts"))
		}
	}
	return dirs
}

// bundled returns the Go fonts compiled into the app.
func bundled() []*Face {
	var out []*Face
	for _, data := range [][]byte{
		goregular.TTF, gobold.TTF, goitalic.TTF, gobolditalic.TTF, gomedium.TTF, gomediumitalic.TTF,
		gomono.TTF, gomonobold.TTF, gomonoitalic.TTF, gomonobolditalic.TTF, gosmallcaps.TTF, gosmallcapsitalic.TTF,
	} {
		f, err := sfnt.Parse(data)
		if err != nil {
			continue
		}
		fc := describe(f, "", 0)
		fc.data = data
		out = append(out, fc)
	}
	return out
}

// fontExts are the file types sfnt can read.
var fontExts = map[string]bool{".ttf": true, ".otf": true, ".ttc": true, ".otc": true}

// scan indexes the bundled fonts and every font under the directories.
// Directories that don't exist are skipped; unreadable fonts are ignored.
func (l *Library) scan() {
	l.scanOnce.Do(func() {
		faces := append([]*Face(nil), l.builtin...)
		var files []string
		seenDir := map[string]bool{}
		for _, d := range l.dirs {
			if abs, err := filepath.Abs(d); err == nil {
				d = abs
			}
			if seenDir[d] {
				continue
			}
			seenDir[d] = true
			filepath.WalkDir(d, func(p string, de os.DirEntry, err error) error {
				if err != nil {
					if de != nil && de.IsDir() {
						return filepath.SkipDir
					}
					return nil
				}
				if !de.IsDir() && fontExts[strings.ToLower(filepath.Ext(p))] {
					files = append(files, p)
				}
				return nil
			})
		}
		found := make([][]*Face, len(files))
		var wg sync.WaitGroup
		sem := make(chan struct{}, max(2, runtime.NumCPU()))
		for i, p := range files {
			wg.Add(1)
			sem <- struct{}{}
			go func() {
				defer func() { <-sem; wg.Done() }()
				found[i] = readFile(p)
			}()
		}
		wg.Wait()
		for _, fs := range found {
			faces = append(faces, fs...)
		}
		l.index(faces)
		applog.Infof("fonts: %d families (%d faces in %d files)", len(l.families), len(faces)-len(l.builtin), len(files))
	})
}

// readFile describes the fonts in one file (several for collections).
func readFile(path string) []*Face {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	c, err := sfnt.ParseCollectionReaderAt(f)
	if err != nil {
		return nil
	}
	var out []*Face
	for i := 0; i < c.NumFonts(); i++ {
		fnt, err := c.Font(i)
		if err != nil {
			continue
		}
		if fc := describe(fnt, path, i); fc.Family != "" {
			out = append(out, fc)
		}
	}
	return out
}

// describe reads a font's family and style names.
func describe(f *sfnt.Font, path string, index int) *Face {
	var buf sfnt.Buffer
	name := func(ids ...sfnt.NameID) string {
		for _, id := range ids {
			if s, err := f.Name(&buf, id); err == nil && strings.TrimSpace(s) != "" {
				return strings.TrimSpace(s)
			}
		}
		return ""
	}
	fc := &Face{
		Family: name(sfnt.NameIDTypographicFamily, sfnt.NameIDFamily),
		Style:  name(sfnt.NameIDTypographicSubfamily, sfnt.NameIDSubfamily),
		Path:   path, Index: index,
	}
	if fc.Style == "" {
		fc.Style = "Regular"
	}
	fc.Weight, fc.Italic = parseStyle(fc.Style)
	st := strings.ToLower(fc.Style)
	for _, w := range []string{"condensed", "narrow", "compressed", "expanded", "extended", "wide"} {
		fc.Stretched = fc.Stretched || strings.Contains(st, w)
	}
	return fc
}

// parseStyle derives the weight and slant from a style name such as
// "SemiBold Italic" or "Black Oblique".
func parseStyle(style string) (weight int, italic bool) {
	s := strings.ToLower(strings.NewReplacer("-", "", " ", "", "_", "").Replace(style))
	italic = strings.Contains(s, "italic") || strings.Contains(s, "oblique")
	weight = 400
	for _, w := range []struct {
		word string
		w    int
	}{ // longest names first, so "extrabold" isn't read as "bold"
		{"extralight", 200}, {"ultralight", 200}, {"semibold", 600}, {"demibold", 600},
		{"extrabold", 800}, {"ultrabold", 800}, {"hairline", 100}, {"thin", 100},
		{"light", 300}, {"medium", 500}, {"bold", 700}, {"heavy", 900}, {"black", 900}, {"book", 400},
	} {
		if strings.Contains(s, w.word) {
			return w.w, italic
		}
	}
	return weight, italic
}

// index groups faces into families. The first face found for a family and
// style wins (bundled fonts come first, then directories in order).
func (l *Library) index(faces []*Face) {
	l.byFamily = map[string][]*Face{}
	builtin := map[string]bool{}
	seen := map[string]bool{}
	var order []string
	for _, f := range faces {
		key := strings.ToLower(f.Family)
		style := key + "|" + strings.ToLower(f.Style)
		if seen[style] {
			continue
		}
		seen[style] = true
		if _, ok := l.byFamily[key]; !ok {
			order = append(order, key)
		}
		l.byFamily[key] = append(l.byFamily[key], f)
		if f.Path == "" {
			builtin[key] = true
		}
	}
	l.families = make([]Family, 0, len(order))
	for _, key := range order {
		fs := l.byFamily[key]
		sort.SliceStable(fs, func(i, j int) bool {
			if fs[i].Italic != fs[j].Italic {
				return !fs[i].Italic
			}
			return fs[i].Weight < fs[j].Weight
		})
		fam := Family{Name: fs[0].Family, Builtin: builtin[key]}
		for _, f := range fs {
			fam.Styles = append(fam.Styles, f.Style)
		}
		l.families = append(l.families, fam)
	}
	sort.SliceStable(l.families, func(i, j int) bool {
		a, b := l.families[i], l.families[j]
		if a.Builtin != b.Builtin {
			return a.Builtin
		}
		return strings.ToLower(a.Name) < strings.ToLower(b.Name)
	})
}

// Families lists every available family: bundled ones first, then the
// system's, alphabetically. The first call scans the font directories.
func (l *Library) Families() []Family {
	l.scan()
	return l.families
}

// Has reports whether a family is available.
func (l *Library) Has(family string) bool {
	return len(l.faces(family)) > 0
}

// faces returns a family's faces. Bundled families answer without waiting
// for the directory scan.
func (l *Library) faces(family string) []*Face {
	key := strings.ToLower(strings.TrimSpace(family))
	var bundledFaces []*Face
	for _, f := range l.builtin {
		if strings.ToLower(f.Family) == key {
			bundledFaces = append(bundledFaces, f)
		}
	}
	if len(bundledFaces) > 0 {
		return bundledFaces
	}
	l.scan()
	return l.byFamily[key]
}

// Resolve picks the face of family closest to the requested style. If the
// family isn't installed it uses DefaultFamily and sets Missing. When the
// family has no bold (or italic) face, the nearest one is returned with
// FakeBold (FakeItalic) set so the renderer can synthesize it.
func (l *Library) Resolve(family string, bold, italic bool) Resolved {
	if strings.TrimSpace(family) == "" {
		family = DefaultFamily
	}
	faces := l.faces(family)
	r := Resolved{Family: family}
	if len(faces) == 0 {
		r.Missing, r.Family = true, DefaultFamily
		faces = l.faces(DefaultFamily)
	}
	want := 400
	if bold {
		want = 700
	}
	// Try faces from the closest match outward until one parses.
	cands := append([]*Face(nil), faces...)
	sort.SliceStable(cands, func(i, j int) bool { return styleCost(cands[i], want, italic) < styleCost(cands[j], want, italic) })
	for _, fc := range cands {
		if f := l.load(fc); f != nil {
			r.Font = f
			r.FakeBold = bold && fc.Weight < 600
			r.FakeItalic = italic && !fc.Italic
			return r
		}
	}
	// Every face failed (e.g. a file vanished after the scan): use Go.
	f := l.load(l.builtin[0])
	return Resolved{Font: f, Family: DefaultFamily, Missing: true, FakeBold: bold, FakeItalic: italic}
}

func styleCost(f *Face, weight int, italic bool) int {
	c := f.Weight - weight
	if c < 0 {
		c = -c
	}
	if f.Italic != italic {
		c += 1000
	}
	if f.Stretched {
		c += 500 // prefer the normal width over Condensed/Expanded faces
	}
	return c
}

// load parses a face (cached). It returns nil if the file can't be read.
func (l *Library) load(fc *Face) *sfnt.Font {
	l.mu.Lock()
	defer l.mu.Unlock()
	if f, ok := l.parsed[fc]; ok {
		return f
	}
	if l.failed[fc] {
		return nil
	}
	data := fc.data
	if data == nil {
		b, err := os.ReadFile(fc.Path)
		if err != nil {
			applog.Warnf("fonts: %v", err)
			l.failed[fc] = true
			return nil
		}
		data = b
	}
	c, err := sfnt.ParseCollection(data)
	var f *sfnt.Font
	if err == nil {
		f, err = c.Font(fc.Index)
	}
	if err != nil {
		applog.Warnf("fonts: %s: %v", fc.Path, err)
		l.failed[fc] = true
		return nil
	}
	l.parsed[fc] = f
	return f
}

// fallbackFamilies cover characters the chosen font lacks, in order:
// broad-coverage fonts commonly installed on Linux, macOS and Windows.
var fallbackFamilies = []string{
	DefaultFamily, "DejaVu Sans", "Noto Sans", "Liberation Sans", "Arial", "Helvetica", "Segoe UI",
	"Noto Sans CJK SC", "Noto Sans CJK JP", "Droid Sans Fallback", "PingFang SC", "Microsoft YaHei", "Arial Unicode MS",
	"Noto Sans Symbols", "Noto Sans Symbols2", "DejaVu Sans Mono", "Segoe UI Symbol",
}

// Fallbacks returns the fonts to try, in order, for characters that the
// chosen font has no glyph for. Only installed fonts are included.
func (l *Library) Fallbacks(bold, italic bool) []*sfnt.Font {
	var out []*sfnt.Font
	for _, fam := range fallbackFamilies {
		if !l.Has(fam) {
			continue
		}
		if r := l.Resolve(fam, bold, italic); r.Font != nil && !r.Missing {
			out = append(out, r.Font)
		}
	}
	return out
}
