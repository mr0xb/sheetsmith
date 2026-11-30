package editor

import (
	"errors"

	"sheetsmith/internal/document"
	"sheetsmith/internal/render"
)

// Text stickers: AddText creates one, SetText edits its text layer.

// AddText adds a text sticker in the first empty cell at or after startCell
// (-1 = first empty cell), adding a page when the sheet is full. t nil uses
// the default text and style.
func (e *Editor) AddText(startCell int, t *render.Text) ImportResult {
	return e.AddTextOnPage(startCell, -1, t)
}

// AddTextOnPage is AddText preferring page (the one the user is looking at;
// -1 = none): its empty cells from startCell on, or free space on it in Free
// placement, then the other pages as usual.
func (e *Editor) AddTextOnPage(startCell, page int, t *render.Text) ImportResult {
	if t == nil {
		t = render.NewText("Text")
	}
	var added []string
	view, err := e.mutate(Change{}, func(d *document.Document) error {
		cell, err := e.freeCell(d, startCell, page)
		if err != nil {
			return err
		}
		s := document.NewTextSticker(t, cell)
		d.Stickers = append(d.Stickers, s)
		added = append(added, s.ID)
		syncItems(d)
		e.pinOnPage(d, s, page)
		return nil
	})
	res := ImportResult{View: view, Added: added}
	if err != nil {
		res.Skipped = []string{err.Error()}
	}
	return res
}

// freeCell returns an empty cell at or after from (preferring page, see
// emptyNear) for a new sticker, adding a page if every cell is taken. Item
// layouts return -1 (syncItems places it).
func (e *Editor) freeCell(d *document.Document, from, page int) (int, error) {
	if d.IsItemLayout() {
		return -1, nil
	}
	per := e.arrange(d).PerPage
	cell := emptyNear(d, per, per*d.Pages, page, from)
	if cell < 0 && per > 0 && d.Pages < maxPages {
		d.Pages++ // sheet is full: continue on a new page
		cell = emptyNear(d, per, per*d.Pages, page, from)
	}
	if cell < 0 {
		return -1, errors.New("no room for another sticker")
	}
	return cell, nil
}

// SetText replaces a sticker's text layer. A text sticker whose name still
// follows its text is renamed to the new text.
func (e *Editor) SetText(id string, t render.Text, ch Change) (View, error) {
	ch.Key = "text:" + id
	return e.withSticker(id, ch, func(_ *document.Document, s *document.Sticker) error {
		if s.Text == nil && s.Source == "" {
			return errors.New("not a text sticker")
		}
		nt := t.Clone()
		nt.Normalize()
		if s.Source == "" && (s.Text == nil || s.Name == render.TextName(s.Text.Text)) {
			s.Name = render.TextName(nt.Text)
		}
		s.Text = nt
		return nil
	})
}
