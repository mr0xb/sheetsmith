package editor

import (
	"errors"
	"math"
	"sort"

	"sheetsmith/internal/document"
)

// Page management and per-sticker size/position (item layouts).

// AddPage appends a blank page.
func (e *Editor) AddPage() (View, error) {
	return e.mutate(Change{}, func(d *document.Document) error {
		if d.Pages >= maxPages {
			return errors.New("that's a lot of pages; remove some first")
		}
		d.Pages = max(d.Pages, e.arrange(d).Pages) + 1
		return nil
	})
}

// RemovePage deletes a page. Stickers on it are taken off the sheet (slot
// layouts) and later pages move up.
func (e *Editor) RemovePage(page int) (View, error) {
	return e.mutate(Change{}, func(d *document.Document) error {
		arr := e.arrange(d)
		if arr.Pages <= 1 {
			return errors.New("a sheet needs at least one page")
		}
		if page < 0 || page >= arr.Pages {
			return errors.New("no such page")
		}
		if d.IsItemLayout() {
			for _, s := range d.Stickers {
				if s.Pos != nil && s.Pos.Page > page {
					s.Pos.Page--
				} else if s.Pos != nil && s.Pos.Page == page {
					s.Pos = nil // repacked onto remaining pages
				}
			}
			d.Pages = max(1, d.Pages-1)
			return nil
		}
		per := arr.PerPage
		for _, s := range d.Stickers {
			switch {
			case s.Cell < 0:
			case s.Cell/per == page:
				s.Cell = -1
			case s.Cell/per > page:
				s.Cell -= per
			}
		}
		d.Pages = arr.Pages - 1
		return nil
	})
}

// RemoveEmptyPages deletes pages without stickers (keeping at least one).
func (e *Editor) RemoveEmptyPages() (View, error) {
	return e.mutate(Change{}, func(d *document.Document) error {
		if d.IsItemLayout() {
			d.Pages = 1 // item layouts only use the pages they need
			return nil
		}
		per := e.arrange(d).PerPage
		if per == 0 {
			return nil
		}
		used := map[int]bool{}
		for _, s := range d.Stickers {
			if s.Cell >= 0 {
				used[s.Cell/per] = true
			}
		}
		pages := make([]int, 0, len(used))
		for p := range used {
			pages = append(pages, p)
		}
		sort.Ints(pages)
		remap := map[int]int{}
		for i, p := range pages {
			remap[p] = i
		}
		for _, s := range d.Stickers {
			if s.Cell >= 0 {
				s.Cell = remap[s.Cell/per]*per + s.Cell%per
			}
		}
		d.Pages = max(1, len(pages))
		return nil
	})
}

// SetStickerSize sets a sticker's own size (item layouts). w or h <= 0
// returns it to the layout's default size.
func (e *Editor) SetStickerSize(id string, w, h float64, ch Change) (View, error) {
	ch.Key = "size:" + id
	return e.withSticker(id, ch, func(_ *document.Document, s *document.Sticker) error {
		if w <= 0 || h <= 0 {
			s.Size = nil
			return nil
		}
		clamp := func(v float64) float64 { return math.Max(9, math.Min(2000, v)) }
		s.Size = &document.Size{W: clamp(w), H: clamp(h)}
		return nil
	})
}

// SetStickerPos moves a sticker on a page (free placement), keeping it on the paper.
func (e *Editor) SetStickerPos(id string, x, y float64, page int, ch Change) (View, error) {
	ch.Key = "pos:" + id
	return e.withSticker(id, ch, func(d *document.Document, s *document.Sticker) error {
		arr := e.arrange(d)
		if arr.Arrange != "free" {
			return errors.New("switch the layout to Free placement to position stickers freely")
		}
		pw, ph := d.Page.Size()
		c := arr.Cells[s.Cell].Rect
		x = math.Max(0, math.Min(pw-c.W, x))
		y = math.Max(0, math.Min(ph-c.H, y))
		page = max(0, min(page, arr.Pages-1))
		s.Pos = &document.Pos{X: x, Y: y, Page: page}
		return nil
	})
}
