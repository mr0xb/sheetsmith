package editor

import (
	"testing"

	"sheetsmith/internal/document"
	"sheetsmith/internal/layout"
)

// cellOf returns the cell of the sticker with id.
func cellOf(t *testing.T, v View, id string) int {
	t.Helper()
	for _, s := range v.Stickers {
		if s.ID == id {
			return s.Cell
		}
	}
	t.Fatalf("sticker %s not found", id)
	return -1
}

// newest returns the sticker added last.
func newest(v View) StickerView { return v.Stickers[len(v.Stickers)-1] }

func TestNewStickersGoOnTheCurrentPage(t *testing.T) {
	e := New(nil) // default grid: 12 cells per page
	imgs := manyPNGs(t, 4)
	first := e.Import(imgs[:3], -1).Added // cells 0, 1, 2
	if _, err := e.AddPage(); err != nil {
		t.Fatal(err)
	}

	// Pasting while looking at page 2 fills its first empty cell.
	res := e.ImportOnPage(imgs[3:], -1, 1)
	pasted := res.Added[0]
	if c := cellOf(t, res.View, pasted); c != 12 {
		t.Fatalf("pasted into cell %d, want 12", c)
	}

	// Duplicating a page 1 sticker while on page 2 puts the copy on page 2.
	v, err := e.DuplicateOnPage(first[0], false, 1)
	if err != nil || newest(v).Cell != 13 {
		t.Fatalf("duplicate onto page 2: cell %d, %v", newest(v).Cell, err)
	}
	// A sticker on the page gets its copy right after it.
	v, _ = e.DuplicateOnPage(pasted, false, 1)
	if newest(v).Cell != 14 {
		t.Fatalf("copy of cell 12 went to %d, want 14", newest(v).Cell)
	}
	// Without a page, the copy stays on the sticker's own page.
	v, _ = e.Duplicate(pasted, false)
	if newest(v).Cell != 15 {
		t.Fatalf("copy without a page went to %d, want 15", newest(v).Cell)
	}
	v, _ = e.Duplicate(first[2], false)
	if newest(v).Cell != 3 {
		t.Fatalf("copy of cell 2 went to %d, want 3", newest(v).Cell)
	}

	// Text added while on page 2.
	tr := e.AddTextOnPage(-1, 1, nil)
	if c := cellOf(t, tr.View, tr.Added[0]); c != 16 {
		t.Fatalf("text went to cell %d, want 16", c)
	}

	// A full page sends copies to the next page with room.
	v, err = e.DuplicateOnPage(pasted, true, -1)
	if err != nil {
		t.Fatal(err)
	}
	v, err = e.AddPage()
	if err != nil {
		t.Fatal(err)
	}
	e.RemoveStickers([]string{first[1]}) // free cell 1 on page 1
	v, err = e.DuplicateOnPage(pasted, false, 1)
	if err != nil || newest(v).Cell != 24 {
		t.Fatalf("page 2 full: copy went to %d, want 24 (page 3); %v", newest(v).Cell, err)
	}
}

func TestFreePlacementPutsNewStickersOnTheCurrentPage(t *testing.T) {
	e := New(nil)
	e.SetLayout(document.LayoutConfig{Type: "free"}, Change{})
	imgs := manyPNGs(t, 3)
	first := e.Import(imgs[:2], -1).Added
	waitAll(t, e)
	e.AddPage()

	res := e.ImportOnPage(imgs[2:], -1, 1)
	v, err := e.DuplicateOnPage(first[0], false, 1)
	if err != nil {
		t.Fatal(err)
	}
	var onPage2 []layout.Rect
	for _, id := range []string{res.Added[0], newest(v).ID} {
		c := v.Cells[cellOf(t, v, id)]
		if c.Page != 1 {
			t.Fatalf("%s is on page %d, want 2", id, c.Page+1)
		}
		onPage2 = append(onPage2, c.Rect)
	}
	a, b := onPage2[0], onPage2[1]
	if a.X < b.X+b.W && b.X < a.X+a.W && a.Y < b.Y+b.H && b.Y < a.Y+a.H {
		t.Fatalf("stickers on page 2 overlap: %+v %+v", a, b)
	}
	if v.Pages != 2 {
		t.Fatalf("pages = %d, want 2", v.Pages)
	}
}

func TestEmptyNear(t *testing.T) {
	d := document.New()
	for _, c := range []int{0, 4, 5, 7} {
		d.Stickers = append(d.Stickers, &document.Sticker{ID: "s", Cell: c})
	}
	// 3 pages of 3 cells: [0 1 2] [3 4 5] [6 7 8]
	for _, c := range []struct{ page, from, want int }{
		{-1, 0, 1}, {-1, 8, 8}, {0, -1, 1}, {1, -1, 3}, {1, 5, 3}, {2, 7, 8}, {2, -1, 6}, {1, 4, 3},
	} {
		if got := emptyNear(d, 3, 9, c.page, c.from); got != c.want {
			t.Errorf("page %d from %d: %d, want %d", c.page, c.from, got, c.want)
		}
	}
	d.Stickers = append(d.Stickers, &document.Sticker{Cell: 3}, &document.Sticker{Cell: 6}, &document.Sticker{Cell: 8})
	if got := emptyNear(d, 3, 9, 1, -1); got != 1 { // page full: wrap to page 1
		t.Errorf("full page: %d, want 1", got)
	}
}
