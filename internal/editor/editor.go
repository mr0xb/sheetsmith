// Package editor is the application core: it owns the open document,
// undo/redo history, loaded sources, preview rendering and export. It has
// no UI or Wails dependencies, so it can be tested directly and reused by a
// CLI or a different frontend.
package editor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"sheetsmith/internal/adjust"
	"sheetsmith/internal/document"
	"sheetsmith/internal/export"
	"sheetsmith/internal/formats"
	"sheetsmith/internal/layout"
	"sheetsmith/internal/params"
	"sheetsmith/internal/render"
)

const (
	historyLimit   = 200
	coalesceWindow = 1500 * time.Millisecond
	previewCacheN  = 400
)

// Editor is safe for concurrent use.
type Editor struct {
	mu       sync.Mutex
	doc      *document.Document
	path     string
	dirty    bool
	undo     []*document.Document
	redo     []*document.Document
	lastKey  string
	lastAt   time.Time
	sources  *sourceCache
	previews map[string][]byte
	pmu      sync.Mutex
	// bundle is set when the open file is a bundle, so saves write one too.
	bundle bool
}

// New creates an editor with an empty document. onSourcesChanged is called
// (from a background goroutine) whenever a source finishes loading.
func New(onSourcesChanged func()) *Editor {
	return &Editor{
		doc:      document.New(),
		sources:  newSourceCache(onSourcesChanged),
		previews: map[string][]byte{},
	}
}

// ---- View: what the UI renders ----

// StickerView is a sticker plus UI-only state.
type StickerView struct {
	*document.Sticker
	PreviewKey string `json:"previewKey"` // changes whenever the preview would change
	Status     string `json:"status"`     // loading | ready | error
	Error      string `json:"error,omitempty"`
	Warning    string `json:"warning,omitempty"` // shown but not fatal (e.g. SVG text skipped)
	OnSheet    bool   `json:"onSheet"`
	Resolution        // effective print DPI (resolution.go)
}

// View is the full editor state sent to the UI after every change.
type View struct {
	Page     layout.Page           `json:"page"`
	Layout   document.LayoutConfig `json:"layout"`
	PageW    float64               `json:"pageW"`
	PageH    float64               `json:"pageH"`
	Pages    int                   `json:"pages"`
	PerPage  int                   `json:"perPage"` // cells per page (slot layouts)
	Arrange  string                `json:"arrange"` // "" slots, "pack" or "free"
	Cells    []layout.Cell         `json:"cells"`
	Stickers []StickerView         `json:"stickers"`
	CanUndo  bool                  `json:"canUndo"`
	CanRedo  bool                  `json:"canRedo"`
	FilePath string                `json:"filePath"`
	Dirty    bool                  `json:"dirty"`
	// Bundle: the file is a bundle, with copies of the images inside.
	Bundle bool `json:"bundle"`
}

// State returns the current view.
func (e *Editor) State() View {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.viewLocked()
}

func (e *Editor) viewLocked() View {
	d := e.doc
	w, h := d.Page.Size()
	arr := e.arrange(d)
	cells := arr.Cells
	v := View{
		Page: d.Page, Layout: d.Layout, PageW: w, PageH: h, Cells: cells,
		Pages: arr.Pages, PerPage: arr.PerPage, Arrange: arr.Arrange,
		Stickers: make([]StickerView, len(d.Stickers)),
		CanUndo:  len(e.undo) > 0, CanRedo: len(e.redo) > 0,
		FilePath: e.path, Dirty: e.dirty,
	}
	v.Bundle = e.bundle
	for i, s := range d.Stickers {
		status, msg, warning := e.sources.status(s.Source)
		onSheet := s.Cell >= 0 && s.Cell < len(cells)
		v.Stickers[i] = StickerView{
			Sticker: s, PreviewKey: previewKey(s, cellFor(cells, s.Cell), status),
			Status: status, Error: msg, Warning: warning, OnSheet: onSheet,
			Resolution: e.resolution(s, cellFor(cells, s.Cell), onSheet),
		}
	}
	return v
}

// arrange lays out a document using the loaded images' aspect ratios.
func (e *Editor) arrange(d *document.Document) layout.Arrangement {
	return d.Arrange(func(s *document.Sticker) (float64, bool) {
		w, h, ok := e.sources.size(s.Source)
		if !ok || h == 0 {
			return 0, false
		}
		return float64(w) / float64(h), true
	})
}

// syncItems gives every sticker its own cell in item layouts.
func syncItems(d *document.Document) {
	if d.IsItemLayout() {
		for i, s := range d.Stickers {
			s.Cell = i
		}
	}
}

// offSheetCell is used to render thumbnails of stickers not on the sheet.
var offSheetCell = layout.Cell{Index: -1, Rect: layout.Rect{W: 144, H: 144}, Shape: layout.ShapeRect}

func cellFor(cells []layout.Cell, i int) layout.Cell {
	if i >= 0 && i < len(cells) {
		return cells[i]
	}
	return offSheetCell
}

// previewKey hashes everything that affects a sticker's pixels.
func previewKey(s *document.Sticker, cell layout.Cell, status string) string {
	h := fnv.New64a()
	enc := json.NewEncoder(h)
	_ = enc.Encode(s.Source)
	_ = enc.Encode(s.Transform)
	_ = enc.Encode(s.Adjustments)
	_ = enc.Encode(s.Text)
	_ = enc.Encode(cell.Rect.W)
	_ = enc.Encode(cell.Rect.H)
	_ = enc.Encode(cell.Shape)
	_ = enc.Encode(cell.Radius)
	_ = enc.Encode(cell.Bleed)
	if cell.Rotated {
		_ = enc.Encode("rotated")
	}
	_ = enc.Encode(status)
	return fmt.Sprintf("%x", h.Sum64())
}

// ---- History ----

// Change describes how a mutation interacts with undo history.
type Change struct {
	// Key groups continuous edits (e.g. dragging a slider) into a single
	// undo step when Continuous is true and the key matches the last change.
	Key        string
	Continuous bool
}

func (e *Editor) mutate(ch Change, fn func(d *document.Document) error) (View, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	before := e.doc.Clone()
	if err := fn(e.doc); err != nil {
		e.doc = before
		return e.viewLocked(), err
	}
	e.doc.Normalize()
	syncItems(e.doc)
	coalesce := ch.Continuous && ch.Key != "" && ch.Key == e.lastKey && time.Since(e.lastAt) < coalesceWindow
	if !coalesce {
		e.undo = append(e.undo, before)
		if len(e.undo) > historyLimit {
			e.undo = e.undo[len(e.undo)-historyLimit:]
		}
	}
	e.redo = nil
	e.lastKey, e.lastAt = ch.Key, time.Now()
	if !ch.Continuous {
		e.lastKey = "" // a discrete change ends any coalescing run
	}
	e.dirty = true
	return e.viewLocked(), nil
}

// Undo reverts the last change.
func (e *Editor) Undo() View {
	e.mu.Lock()
	defer e.mu.Unlock()
	if n := len(e.undo); n > 0 {
		e.redo = append(e.redo, e.doc)
		e.doc = e.undo[n-1]
		e.undo = e.undo[:n-1]
		e.dirty, e.lastKey = true, ""
	}
	return e.viewLocked()
}

// Redo re-applies an undone change.
func (e *Editor) Redo() View {
	e.mu.Lock()
	defer e.mu.Unlock()
	if n := len(e.redo); n > 0 {
		e.undo = append(e.undo, e.doc)
		e.doc = e.redo[n-1]
		e.redo = e.redo[:n-1]
		e.dirty, e.lastKey = true, ""
	}
	return e.viewLocked()
}

// ---- Documents ----

// NewDocument replaces the document with an empty one.
func (e *Editor) NewDocument() View {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.doc, e.path, e.dirty = document.New(), "", false
	e.undo, e.redo, e.lastKey = nil, nil, ""
	e.bundle = false
	return e.viewLocked()
}

// Open loads a project file or bundle.
func (e *Editor) Open(path string) (View, error) {
	d, bundle, err := openDocument(path)
	if err != nil {
		return e.State(), err
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.doc, e.path, e.dirty = d, path, false
	e.undo, e.redo, e.lastKey = nil, nil, ""
	e.bundle = bundle
	for _, s := range d.Stickers {
		e.sources.get(s.Source) // start loading in the background
	}
	return e.viewLocked(), nil
}

// Save writes the project. An empty path reuses the current one.
func (e *Editor) Save(path string) (View, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if path == "" {
		path = e.path
	}
	if path == "" {
		return e.viewLocked(), errors.New("no file name")
	}
	if filepath.Ext(path) == "" {
		path += "." + document.FileExtension
	}
	if err := e.writeLocked(path); err != nil {
		return e.viewLocked(), err
	}
	e.path, e.dirty = path, false
	return e.viewLocked(), nil
}

// ---- Page & layout ----

// SetPage changes paper size/orientation/background.
func (e *Editor) SetPage(p layout.Page, ch Change) (View, error) {
	ch.Key = "page"
	return e.mutate(ch, func(d *document.Document) error {
		if p.SizeID == layout.CustomPageID && (p.CustomW < 72 || p.CustomH < 72) {
			return errors.New("custom page must be at least 1 inch on each side")
		}
		d.Page = p
		return nil
	})
}

// SetLayout changes the layout type and/or values.
func (e *Editor) SetLayout(cfg document.LayoutConfig, ch Change) (View, error) {
	ch.Key = "layout"
	return e.mutate(ch, func(d *document.Document) error {
		if _, ok := layout.Get(cfg.Type); !ok {
			return fmt.Errorf("unknown layout %q", cfg.Type)
		}
		// Item layouts work out their pages from the stickers rather than
		// storing them, so remember how many were showing.
		oldPages := e.arrange(d).Pages
		if cfg.Type != d.Layout.Type {
			// (Values for other layouts are dropped by Normalize.)
			for _, s := range d.Stickers {
				s.Pos = nil // positions from a previous free layout
			}
		}
		d.Layout = cfg
		// Label templates dictate the paper.
		if l, _ := layout.Get(cfg.Type); l != nil {
			if ps, ok := l.(layout.PageSuggester); ok {
				if id, landscape, ok := ps.SuggestPage(params.Normalize(layout.Specs(l), cfg.Values)); ok {
					d.Page.SizeID, d.Page.Landscape = id, landscape
				}
			}
		}
		// Keep the pages that were showing, and add pages so stickers don't
		// fall off the sheet when the layout now fits fewer per page (not
		// while dragging a slider, which would leave pages behind).
		if !ch.Continuous {
			e.growPages(d, oldPages, -1)
		}
		return nil
	})
}

// growPages raises d.Pages (slot layouts) to at least minPages and to
// enough pages for every placed sticker's cell; with count >= 0, instead of
// cells, enough for count stickers packed from the first cell.
func (e *Editor) growPages(d *document.Document, minPages, count int) {
	if d.IsItemLayout() {
		return
	}
	pages := max(d.Pages, minPages)
	if per := e.arrange(d).PerPage; per > 0 {
		if count >= 0 {
			pages = max(pages, (count+per-1)/per)
		} else {
			for _, s := range d.Stickers {
				if s.Cell >= 0 {
					pages = max(pages, s.Cell/per+1)
				}
			}
		}
	}
	d.Pages = min(pages, maxPages)
}

// ---- Stickers ----

// ImportResult reports which files could not be imported.
type ImportResult struct {
	View    View     `json:"view"`
	Added   []string `json:"added"` // new sticker IDs
	Skipped []string `json:"skipped"`
}

// cutContourRes is the resolution (px per point, ≈ 288 DPI) die-cut
// outlines are traced at; contours are then simplified to vectors.
const cutContourRes = 4.0

// maxPages caps automatic page creation.
const maxPages = 100

// Import adds image files (or every supported file inside dropped folders),
// filling empty cells starting at startCell (-1 = first empty cell).
func (e *Editor) Import(paths []string, startCell int) ImportResult {
	return e.ImportOnPage(paths, startCell, -1)
}

// ImportOnPage is Import preferring page (the one the user is looking at;
// -1 = none): its empty cells from startCell on, or free space on it in Free
// placement, then the other pages as usual.
func (e *Editor) ImportOnPage(paths []string, startCell, page int) ImportResult {
	var files, skipped []string
	for _, p := range paths {
		info, err := os.Stat(p)
		if err != nil {
			skipped = append(skipped, filepath.Base(p)+": "+err.Error())
			continue
		}
		if info.IsDir() {
			entries, _ := os.ReadDir(p)
			for _, en := range entries {
				fp := filepath.Join(p, en.Name())
				if !en.IsDir() && formats.Supported(fp) {
					files = append(files, fp)
				}
			}
			continue
		}
		if !formats.Supported(p) {
			skipped = append(skipped, filepath.Base(p)+": unsupported file type")
			continue
		}
		files = append(files, p)
	}

	if page >= 0 && e.freePlacement() {
		e.awaitSizes(files)
	}

	var added []string
	view, _ := e.mutate(Change{}, func(d *document.Document) error {
		next := startCell
		for _, f := range files {
			cell := -1
			if !d.IsItemLayout() {
				per := e.arrange(d).PerPage
				cell = emptyNear(d, per, per*d.Pages, page, next)
				if cell < 0 && per > 0 && d.Pages < maxPages {
					d.Pages++ // sheet is full: continue on a new page
					cell = emptyNear(d, per, per*d.Pages, page, next)
				}
			}
			s := document.NewSticker(f, cell)
			d.Stickers = append(d.Stickers, s)
			added = append(added, s.ID)
			if cell >= 0 {
				next = cell + 1
			}
			e.sources.get(f) // begin decoding now
			syncItems(d)
			e.pinOnPage(d, s, page)
		}
		if len(files) == 0 {
			return errors.New("nothing to import")
		}
		return nil
	})
	return ImportResult{View: view, Added: added, Skipped: skipped}
}

// nextEmpty finds the first free cell at or after from, wrapping around once.
func nextEmpty(d *document.Document, n, from int) int {
	if from < 0 || from >= n {
		from = 0
	}
	for i := 0; i < n; i++ {
		c := (from + i) % n
		if _, used := d.StickerAt(c); !used {
			return c
		}
	}
	return -1
}

func (e *Editor) withSticker(id string, ch Change, fn func(d *document.Document, s *document.Sticker) error) (View, error) {
	return e.mutate(ch, func(d *document.Document) error {
		s, ok := d.Sticker(id)
		if !ok {
			return fmt.Errorf("sticker %s not found", id)
		}
		return fn(d, s)
	})
}

// SetTransform updates a sticker's placement controls.
func (e *Editor) SetTransform(id string, v params.Values, ch Change) (View, error) {
	ch.Key = "transform:" + id
	return e.withSticker(id, ch, func(_ *document.Document, s *document.Sticker) error {
		s.Transform = params.Normalize(render.TransformSpecs(), v)
		return nil
	})
}

// SetAdjustments replaces a sticker's adjustment stack.
func (e *Editor) SetAdjustments(id string, stack []adjust.Instance, ch Change) (View, error) {
	ch.Key = "adjust:" + id
	return e.withSticker(id, ch, func(_ *document.Document, s *document.Sticker) error {
		s.Adjustments = adjust.Normalize(stack)
		return nil
	})
}

// ApplyAdjustments sets (or appends to) the adjustment stack of several
// stickers in one undo step, giving each its own instance IDs.
func (e *Editor) ApplyAdjustments(ids []string, stack []adjust.Instance, appendTo bool) (View, error) {
	return e.mutate(Change{}, func(d *document.Document) error {
		for _, id := range ids {
			s, ok := d.Sticker(id)
			if !ok {
				continue
			}
			add := adjust.Clone(stack, true)
			if appendTo {
				s.Adjustments = append(s.Adjustments, add...)
			} else {
				s.Adjustments = add
			}
		}
		return nil
	})
}

// Rename sets a sticker's display name.
func (e *Editor) Rename(id, name string) (View, error) {
	return e.withSticker(id, Change{}, func(_ *document.Document, s *document.Sticker) error {
		name = strings.TrimSpace(name)
		if name == "" {
			return errors.New("name cannot be empty")
		}
		s.Name = name
		return nil
	})
}

// CopySettings copies transform and/or adjustments from one sticker to others.
func (e *Editor) CopySettings(fromID string, toIDs []string, transform, adjustments bool) (View, error) {
	return e.mutate(Change{}, func(d *document.Document) error {
		src, ok := d.Sticker(fromID)
		if !ok {
			return fmt.Errorf("sticker %s not found", fromID)
		}
		for _, id := range toIDs {
			dst, ok := d.Sticker(id)
			if !ok || dst == src {
				continue
			}
			if transform {
				dst.Transform = src.Transform.Clone()
			}
			if adjustments {
				dst.Adjustments = adjust.Clone(src.Adjustments, true)
			}
		}
		return nil
	})
}

// MoveSticker places a sticker in a cell, swapping with any occupant.
// cell -1 takes it off the sheet.
func (e *Editor) MoveSticker(id string, cell int) (View, error) {
	return e.withSticker(id, Change{}, func(d *document.Document, s *document.Sticker) error {
		if d.IsItemLayout() { // reorder: swap places in the packing order
			if cell < 0 || cell >= len(d.Stickers) {
				return errors.New("no sticker there")
			}
			i := s.Cell
			d.Stickers[i], d.Stickers[cell] = d.Stickers[cell], d.Stickers[i]
			return nil
		}
		if cell >= len(e.arrange(d).Cells) {
			return errors.New("cell is outside the layout")
		}
		if cell >= 0 {
			if other, ok := d.StickerAt(cell); ok && other != s {
				other.Cell = s.Cell
			}
		}
		s.Cell = cell
		return nil
	})
}

// RemoveStickers deletes stickers.
func (e *Editor) RemoveStickers(ids []string) (View, error) {
	del := map[string]bool{}
	for _, id := range ids {
		del[id] = true
	}
	return e.mutate(Change{}, func(d *document.Document) error {
		kept := d.Stickers[:0]
		for _, s := range d.Stickers {
			if !del[s.ID] {
				kept = append(kept, s)
			}
		}
		d.Stickers = kept
		return nil
	})
}

// Duplicate copies a sticker (with its settings) into the next empty cell on
// its page, or into every empty cell when fill is true.
func (e *Editor) Duplicate(id string, fill bool) (View, error) {
	return e.DuplicateOnPage(id, fill, -1)
}

// DuplicateOnPage is Duplicate onto page (the one the user is looking at;
// -1 = the sticker's own page): a single copy goes right after the sticker
// when it is on that page, else into the page's first empty cell (or free
// space on it in Free placement), and onto another page only when that one
// is full.
func (e *Editor) DuplicateOnPage(id string, fill bool, page int) (View, error) {
	return e.withSticker(id, Change{}, func(d *document.Document, s *document.Sticker) error {
		clone := func(cell int) *document.Sticker {
			c := *s
			c.ID = adjust.NewID()
			c.Cell = cell
			c.Pos = nil
			c.Transform = s.Transform.Clone()
			c.Adjustments = adjust.Clone(s.Adjustments, true)
			c.Text = s.Text.Clone()
			c.Merge, c.MergedFrom = nil, nil // a copy is neither a template nor a merged label
			if s.Size != nil {
				sz := *s.Size
				c.Size = &sz
			}
			return &c
		}
		count := 0
		arr := e.arrange(d)
		if page < 0 && s.Cell >= 0 && s.Cell < len(arr.Cells) {
			page = arr.Cells[s.Cell].Page
		}
		if d.IsItemLayout() {
			// Add copies until the next one would need another page.
			pages := arr.Pages
			for count < 500 {
				c := clone(len(d.Stickers))
				d.Stickers = append(d.Stickers, c)
				syncItems(d)
				if !fill {
					e.pinOnPage(d, c, page)
				}
				if e.arrange(d).Pages > pages {
					d.Stickers = d.Stickers[:len(d.Stickers)-1]
					break
				}
				count++
				if !fill {
					break
				}
			}
			if count == 0 {
				return errors.New("no room left on the current pages; add a page first")
			}
			return nil
		}
		n, per := len(arr.Cells), arr.PerPage
		from := s.Cell + 1
		if s.Cell < 0 || per <= 0 || s.Cell/per != page {
			from = -1 // not on that page: start at its first cell
		}
		for {
			cell := emptyNear(d, per, n, page, from)
			if cell < 0 {
				break
			}
			d.Stickers = append(d.Stickers, clone(cell))
			count++
			if !fill {
				break
			}
		}
		if count == 0 {
			return errors.New("no empty cells left; add rows/columns or remove a sticker")
		}
		return nil
	})
}

// AutoArrange places stickers into cells in their list order, filling gaps
// and adding pages as needed (item layouts: repacks everything).
func (e *Editor) AutoArrange() (View, error) {
	return e.mutate(Change{}, func(d *document.Document) error {
		if d.IsItemLayout() {
			for _, s := range d.Stickers {
				s.Pos = nil // repack everything
			}
			return nil
		}
		placed := 0
		for _, s := range d.Stickers {
			if s.Cell >= 0 {
				placed++
			}
		}
		// Add pages for every sticker on the sheet: compacting them into
		// fewer cells per page (e.g. the Cricut area) may need more pages.
		e.growPages(d, 0, placed)
		n := len(e.arrange(d).Cells)
		sort.SliceStable(d.Stickers, func(i, j int) bool {
			a, b := d.Stickers[i].Cell, d.Stickers[j].Cell
			if a < 0 {
				a = math.MaxInt
			}
			if b < 0 {
				b = math.MaxInt
			}
			return a < b
		})
		for i, s := range d.Stickers {
			if i < n {
				s.Cell = i
			} else {
				s.Cell = -1
			}
		}
		return nil
	})
}

// ---- Rendering ----

// Preview renders a sticker as PNG at pxPerPt for the UI (cached).
func (e *Editor) Preview(ctx context.Context, id string, pxPerPt float64) ([]byte, error) {
	pxPerPt = math.Max(0.25, math.Min(pxPerPt, 6))
	e.mu.Lock()
	s, ok := e.doc.Sticker(id)
	if !ok {
		e.mu.Unlock()
		return nil, fmt.Errorf("sticker %s not found", id)
	}
	cells := e.arrange(e.doc).Cells
	snap := *s
	snap.Transform = s.Transform.Clone()
	snap.Adjustments = adjust.Clone(s.Adjustments, false)
	snap.Text = s.Text.Clone()
	cell := cellFor(cells, s.Cell)
	e.mu.Unlock()

	src, err := e.sources.wait(ctx, snap.Source)
	if err != nil {
		return nil, err
	}
	key := fmt.Sprintf("%s|%s|%.3f", id, previewKey(&snap, cell, StatusReady), pxPerPt)
	e.pmu.Lock()
	if b, ok := e.previews[key]; ok {
		e.pmu.Unlock()
		return b, nil
	}
	e.pmu.Unlock()

	img := render.RenderCell(render.Request{
		Source: src.proxy, Cell: cell, PxPerPt: pxPerPt,
		Transform: snap.Transform, Adjustments: snap.Adjustments, Text: snap.Text, Quality: render.Preview,
	})
	var buf bytes.Buffer
	if err := (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&buf, img); err != nil {
		return nil, err
	}
	b := buf.Bytes()
	e.pmu.Lock()
	if len(e.previews) >= previewCacheN {
		e.previews = map[string][]byte{}
	}
	e.previews[key] = b
	e.pmu.Unlock()
	return b, nil
}

// CutPreview returns a die-cut sticker's cut line as SVG path data in page
// points (empty when the sticker has no die-cut outline). It is traced at
// a lower resolution than exports and cached like previews.
func (e *Editor) CutPreview(ctx context.Context, id string) (string, error) {
	e.mu.Lock()
	s, ok := e.doc.Sticker(id)
	if !ok {
		e.mu.Unlock()
		return "", fmt.Errorf("sticker %s not found", id)
	}
	cells := e.arrange(e.doc).Cells
	snap := *s
	snap.Transform = s.Transform.Clone()
	snap.Adjustments = adjust.Clone(s.Adjustments, false)
	snap.Text = s.Text.Clone()
	cell := cellFor(cells, s.Cell)
	e.mu.Unlock()
	if !snap.Transform.Bool("dieCut", false) {
		return "", nil
	}
	src, err := e.sources.wait(ctx, snap.Source)
	if err != nil {
		return "", err
	}
	key := "cut|" + id + "|" + previewKey(&snap, cell, StatusReady) + fmt.Sprint(cell.Rect.X, cell.Rect.Y)
	e.pmu.Lock()
	if b, ok := e.previews[key]; ok {
		e.pmu.Unlock()
		return string(b), nil
	}
	e.pmu.Unlock()
	loops, _ := render.CutContour(render.Request{
		Source: src.proxy, Cell: cell, PxPerPt: 1.5,
		Transform: snap.Transform, Adjustments: snap.Adjustments, Text: snap.Text, Quality: render.Preview,
	})
	d := export.PolyPath(loops).SVGData()
	e.pmu.Lock()
	e.previews[key] = []byte(d)
	e.pmu.Unlock()
	return d, nil
}

// ExportResult reports what an export produced.
type ExportResult struct {
	Paths    []string `json:"paths"`
	Warnings []string `json:"warnings"`
	// Notes say what to do next with the files (e.g. the size to give a
	// Cricut Print Then Cut image in Design Space).
	Notes []string `json:"notes,omitempty"`
}

// ExportReport is what an export has to tell the user besides the files.
type ExportReport struct {
	Warnings []string
	Notes    []string
}

// Export renders every page at print quality with the given exporter.
// open creates the file for a page (multi-page exporters ask for page 0 only).
func (e *Editor) Export(ctx context.Context, exporterID string, v params.Values, open export.Output, progress func(done, total int)) (ExportReport, error) {
	ex, ok := export.Get(exporterID)
	if !ok {
		return ExportReport{}, fmt.Errorf("unknown exporter %q", exporterID)
	}
	v = params.Normalize(export.Specs(ex), v)

	e.mu.Lock()
	doc := e.doc.Clone()
	arr := e.arrange(doc)
	e.mu.Unlock()

	pw, ph := doc.Page.Size()
	var rep ExportReport
	seen := map[string]bool{}
	job := export.Job{PageW: pw, PageH: ph, Progress: progress, Warn: func(msg string) {
		if !seen[msg] {
			seen[msg] = true
			rep.Warnings = append(rep.Warnings, msg)
		}
	}, Note: func(msg string) { rep.Notes = append(rep.Notes, msg) }}
	if bg, err := params.ParseHexColor(doc.Page.Background); err == nil {
		job.Background = &bg
	}
	job.Pages = make([]export.Page, arr.Pages)
	for _, c := range arr.Cells {
		job.Pages[c.Page].Cells = append(job.Pages[c.Page].Cells, c)
	}

	// Stickers sharing a source (duplicates) share one full-res decode.
	uses := map[string]int{}
	for _, s := range doc.Stickers {
		uses[s.Source]++
	}
	fulls := newFullCache(uses)

	placed := make([]*document.Sticker, 0, len(doc.Stickers))
	for _, s := range doc.Stickers {
		if s.Cell >= 0 && s.Cell < len(arr.Cells) {
			placed = append(placed, s)
		}
	}
	sort.Slice(placed, func(i, j int) bool { return placed[i].Cell < placed[j].Cell })

	for _, s := range placed {
		s := s
		cell := arr.Cells[s.Cell]
		item := export.Item{Name: s.Name, Cell: cell, Render: func(ctx context.Context, pxPerPt float64) (*imageNRGBA, error) {
			src, err := e.sources.wait(ctx, s.Source)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", s.Name, err)
			}
			img := src.proxy
			if src.isProxy() {
				up := cell.Upright().Rect // the sticker's own frame, not its footprint
				cw, ch := up.W*pxPerPt, up.H*pxPerPt
				if render.SourceScale(float64(img.Rect.Dx()), float64(img.Rect.Dy()), cw, ch, s.Transform) > 1.02 {
					if full, err := fulls.get(ctx, s.Source); err == nil {
						img = full
					}
				}
			}
			return render.RenderCell(render.Request{
				Source: img, Cell: cell, PxPerPt: pxPerPt,
				Transform: s.Transform, Adjustments: s.Adjustments, Text: s.Text, Quality: render.Print,
			}), nil
		}}
		if s.Transform.Bool("dieCut", false) {
			// Trace the die-cut outline from the artwork (after adjustments).
			item.CutPath = func(ctx context.Context) (export.Path, error) {
				src, err := e.sources.wait(ctx, s.Source)
				if err != nil {
					return nil, fmt.Errorf("%s: %w", s.Name, err)
				}
				loops, _ := render.CutContour(render.Request{
					Source: src.proxy, Cell: cell, PxPerPt: cutContourRes,
					Transform: s.Transform, Adjustments: s.Adjustments, Text: s.Text, Quality: render.Print,
				})
				return export.PolyPath(loops), nil
			}
		}
		job.Pages[cell.Page].Items = append(job.Pages[cell.Page].Items, item)
	}
	if len(placed) == 0 {
		return rep, errors.New("the sheet is empty; import some images first")
	}
	// Drop trailing pages with nothing on them.
	for len(job.Pages) > 1 && len(job.Pages[len(job.Pages)-1].Items) == 0 {
		job.Pages = job.Pages[:len(job.Pages)-1]
	}
	err := ex.Export(ctx, job, v, open)
	return rep, err
}
