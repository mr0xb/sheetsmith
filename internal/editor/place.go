package editor

import (
	"context"
	"time"

	"sheetsmith/internal/document"
	"sheetsmith/internal/layout"
)

// Where new stickers go. The UI passes the page the user is looking at, so
// pasted, imported, duplicated and new text stickers land there instead of
// on the first page with room. A page < 0 means no preference.

// emptyNear returns an empty cell for a new sticker, preferring page: its
// cells from `from` on (wrapping within the page), then the following pages
// and finally the earlier ones. per is the number of cells on a page and n
// the number of cells in all. With no page preference it is nextEmpty. -1
// when every cell is taken.
func emptyNear(d *document.Document, per, n, page, from int) int {
	if page < 0 || per <= 0 || (page+1)*per > n {
		return nextEmpty(d, n, from)
	}
	lo := page * per
	if from < lo || from >= lo+per {
		from = lo
	}
	for i := 0; i < per; i++ {
		c := lo + (from-lo+i)%per
		if _, used := d.StickerAt(c); !used {
			return c
		}
	}
	return nextEmpty(d, n, lo+per)
}

// pinOnPage puts s, a sticker just added, into free space on page when the
// layout is Free placement, so it isn't packed onto the first page with
// room. It reports whether it did: not when there's no page preference, the
// layout is another one, or the page has no room left for s.
func (e *Editor) pinOnPage(d *document.Document, s *document.Sticker, page int) bool {
	if page < 0 {
		return false
	}
	arr := e.arrange(d)
	if arr.Arrange != layout.ArrangeFree || s.Cell < 0 || s.Cell >= len(arr.Cells) {
		return false
	}
	var taken []layout.Rect
	for i, c := range arr.Cells {
		if i != s.Cell && c.Page == page {
			taken = append(taken, c.Rect)
		}
	}
	me := arr.Cells[s.Cell].Rect
	pw, ph := d.Page.Size()
	x, y, ok := layout.FreeSpot(pw, ph, d.Layout.Values, me.W, me.H, taken)
	if !ok {
		return false
	}
	s.Pos = &document.Pos{X: x, Y: y, Page: page}
	return true
}

// freePlacement reports whether the open sheet uses the Free placement layout.
func (e *Editor) freePlacement() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	l, ok := layout.Get(e.doc.Layout.Type)
	return ok && l.Info().Arrange == layout.ArrangeFree
}

// awaitSizes waits a little for new images to load, so Free placement knows
// their size before giving them a spot on a page. Those still loading after
// that are packed wherever there's room, as before.
func (e *Editor) awaitSizes(files []string) {
	for _, f := range files {
		e.sources.get(f)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	for _, f := range files {
		if _, err := e.sources.wait(ctx, f); err != nil && ctx.Err() != nil {
			return // out of time
		}
	}
}
