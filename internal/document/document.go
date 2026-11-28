// Package document is the saved project model. It holds only data; the
// editor package owns mutation, history and rendering.
package document

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"

	"sheetsmith/internal/adjust"
	"sheetsmith/internal/fsutil"
	"sheetsmith/internal/layout"
	"sheetsmith/internal/merge"
	"sheetsmith/internal/params"
	"sheetsmith/internal/render"
)

// FileExtension for project files.
const FileExtension = "sheetsmith"

// CurrentVersion of the file format. Bump it and add a migration in Load
// when making incompatible changes.
const CurrentVersion = 1

// Document is one printable sheet.
type Document struct {
	Version  int          `json:"version"`
	Page     layout.Page  `json:"page"`
	Layout   LayoutConfig `json:"layout"`
	Stickers []*Sticker   `json:"stickers"`
	// Pages is the number of sheets (at least 1). Item layouts may need more
	// and add them automatically.
	Pages int `json:"pages"`
}

// LayoutConfig selects a layout plugin and its values.
type LayoutConfig struct {
	Type   string        `json:"type"`
	Values params.Values `json:"values"`
}

// Sticker is one placed image. Every sticker has its own transform and
// adjustment stack, independent of all others.
type Sticker struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Source      string            `json:"source"` // absolute path of the original file
	Cell        int               `json:"cell"`   // -1 = not placed on the sheet
	Transform   params.Values     `json:"transform"`
	Adjustments []adjust.Instance `json:"adjustments"`
	// Rev increments on every change; the UI uses it to refresh previews.
	Rev int `json:"rev"`
	// Size and Pos are used by item layouts (auto-pack, free placement).
	// Size nil = the layout's default size; Pos nil = placed automatically.
	Size *Size `json:"size,omitempty"`
	Pos  *Pos  `json:"pos,omitempty"`
	// Text is the sticker's text layer. Text stickers have Text and no
	// Source; an image sticker with Text gets the text drawn over it.
	Text *render.Text `json:"text,omitempty"`
	// Mail merge: Merge is set on a template (its data file and options),
	// MergedFrom on the stickers generated from it, one per data row.
	Merge      *merge.Settings `json:"merge,omitempty"`
	MergedFrom *merge.Origin   `json:"mergedFrom,omitempty"`
	// RelSource is Source relative to the project file's folder, with
	// forward slashes, for finding images that moved along with the
	// project. In a bundle it names the image inside the bundle.
	RelSource string `json:"relSource,omitempty"`
}

// Size is a sticker's own size in points.
type Size struct {
	W float64 `json:"w"`
	H float64 `json:"h"`
}

// Pos is a sticker's position on a page in points (free placement).
type Pos struct {
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
	Page int     `json:"page"`
}

// New returns an empty Letter-size document with the default grid.
func New() *Document {
	d := &Document{
		Version: CurrentVersion,
		Page:    layout.DefaultPage(),
		Layout:  LayoutConfig{Type: "grid"},
	}
	d.Normalize()
	return d
}

// NewSticker creates a sticker for a source file with default settings.
func NewSticker(source string, cell int) *Sticker {
	name := filepath.Base(source)
	return &Sticker{
		ID:          adjust.NewID(),
		Name:        name,
		Source:      source,
		Cell:        cell,
		Transform:   params.Defaults(render.TransformSpecs()),
		Adjustments: []adjust.Instance{},
	}
}

// Normalize repairs anything invalid (e.g. from an older file or a plugin
// that no longer exists) so the rest of the app can trust the document.
func (d *Document) Normalize() {
	if d.Version == 0 {
		d.Version = CurrentVersion
	}
	if d.Pages < 1 {
		d.Pages = 1
	}
	if d.Page.SizeID == "" {
		d.Page = layout.DefaultPage()
	}
	if _, err := params.ParseHexColor(d.Page.Background); err != nil {
		d.Page.Background = "#ffffff"
	}
	l, ok := layout.Get(d.Layout.Type)
	if !ok {
		d.Layout.Type = "grid"
		l, _ = layout.Get("grid")
	}
	d.Layout.Values = params.Normalize(layout.Specs(l), d.Layout.Values)
	seen := map[string]bool{}
	kept := d.Stickers[:0]
	for _, s := range d.Stickers {
		if s == nil {
			continue
		}
		if s.ID == "" || seen[s.ID] {
			s.ID = adjust.NewID()
		}
		seen[s.ID] = true
		s.Transform = params.Normalize(render.TransformSpecs(), s.Transform)
		s.Adjustments = adjust.Normalize(s.Adjustments)
		if s.Text != nil {
			s.Text.Normalize()
		}
		if s.Merge != nil {
			s.Merge.Normalize()
		}
		if s.Size != nil && (s.Size.W <= 0 || s.Size.H <= 0) {
			s.Size = nil
		}
		kept = append(kept, s)
	}
	d.Stickers = kept
}

// Clone deep-copies the document (used for undo history).
func (d *Document) Clone() *Document {
	c := *d
	c.Layout.Values = d.Layout.Values.Clone()
	c.Stickers = make([]*Sticker, len(d.Stickers))
	for i, s := range d.Stickers {
		cs := *s
		cs.Transform = s.Transform.Clone()
		cs.Adjustments = adjust.Clone(s.Adjustments, false)
		cs.Text = s.Text.Clone()
		if s.Merge != nil {
			m := *s.Merge
			cs.Merge = &m
		}
		if s.MergedFrom != nil {
			o := *s.MergedFrom
			cs.MergedFrom = &o
		}
		if s.Size != nil {
			sz := *s.Size
			cs.Size = &sz
		}
		if s.Pos != nil {
			ps := *s.Pos
			cs.Pos = &ps
		}
		c.Stickers[i] = &cs
	}
	return &c
}

// Sticker finds a sticker by ID.
func (d *Document) Sticker(id string) (*Sticker, bool) {
	for _, s := range d.Stickers {
		if s.ID == id {
			return s, true
		}
	}
	return nil, false
}

// StickerAt returns the sticker occupying a cell.
func (d *Document) StickerAt(cell int) (*Sticker, bool) {
	for _, s := range d.Stickers {
		if s.Cell == cell {
			return s, true
		}
	}
	return nil, false
}

// AspectFunc reports a sticker's image aspect ratio (width / height), if known.
type AspectFunc func(s *Sticker) (float64, bool)

// Arrange lays out the document. For item layouts (auto-pack, free) each
// sticker gets the cell with its own index; aspect supplies image shapes.
func (d *Document) Arrange(aspect AspectFunc) layout.Arrangement {
	w, h := d.Page.Size()
	l, ok := layout.Get(d.Layout.Type)
	if !ok {
		return layout.Arrangement{Pages: 1}
	}
	var items []layout.Item
	if il, ok := l.(layout.ItemLayout); ok {
		def := il.DefaultSize(params.Normalize(layout.Specs(l), d.Layout.Values))
		for _, s := range d.Stickers {
			items = append(items, itemFor(s, def, aspect))
		}
	}
	a, _, err := layout.Compute(d.Layout.Type, w, h, d.Layout.Values, d.Pages, items)
	if err != nil {
		return layout.Arrangement{Pages: 1}
	}
	return a
}

// IsItemLayout reports whether stickers size and place themselves.
func (d *Document) IsItemLayout() bool {
	l, ok := layout.Get(d.Layout.Type)
	if !ok {
		return false
	}
	_, item := l.(layout.ItemLayout)
	return item
}

func itemFor(s *Sticker, def float64, aspect AspectFunc) layout.Item {
	var it layout.Item
	if s.Size != nil {
		it.W, it.H = s.Size.W, s.Size.H
	} else {
		ar := 1.0
		if aspect != nil {
			if a, ok := aspect(s); ok && a > 0 {
				ar = a
			}
		}
		if r := math.Abs(math.Mod(s.Transform.Float("rotation", 0), 180)); r > 45 && r < 135 {
			ar = 1 / ar // rotated a quarter turn
		}
		if ar >= 1 {
			it.W, it.H = def, def/ar
		} else {
			it.W, it.H = def*ar, def
		}
	}
	if s.Pos != nil {
		it.X, it.Y, it.Page, it.Placed = s.Pos.X, s.Pos.Y, s.Pos.Page, true
	}
	return it
}

// Save writes the document as indented JSON. The write is atomic: a crash
// or full disk midway leaves the previous file intact.
func (d *Document) Save(path string) error {
	b, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return err
	}
	return fsutil.WriteFileAtomic(path, b)
}

// Load reads a plain project file (Open also reads bundles). Images that
// are no longer at their saved path are looked for relative to the project.
func Load(path string) (*Document, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	d, err := decode(b, path)
	if err != nil {
		return nil, err
	}
	d.ResolveSources(filepath.Dir(path))
	return d, nil
}

// decode parses project JSON read from path, migrating older versions.
func decode(b []byte, path string) (*Document, error) {
	var d Document
	if err := json.Unmarshal(b, &d); err != nil {
		return nil, fmt.Errorf("%s is not a valid project: %w", filepath.Base(path), err)
	}
	if d.Version > CurrentVersion {
		return nil, fmt.Errorf("%s was made by a newer version of Sheetsmith", filepath.Base(path))
	}
	// Migrations for older versions go here.
	d.Version = CurrentVersion
	d.Normalize()
	return &d, nil
}
