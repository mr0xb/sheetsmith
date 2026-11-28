// Package layout defines page sizes and the layouts that divide a page into
// cells (one sticker per cell). All lengths are PDF points: 72 pt = 1 inch.
package layout

import "sheetsmith/internal/registry"

// PageSize is a named paper size, portrait orientation.
type PageSize struct {
	ID    string  `json:"id"`
	Name  string  `json:"name"`
	Group string  `json:"group"`
	W     float64 `json:"w"`
	H     float64 `json:"h"`
}

var pages = registry.New[PageSize]("page size")

// RegisterPage adds a paper size to the picker.
func RegisterPage(order int, p PageSize) { pages.Register(p.ID, order, p) }

// Pages lists every paper size.
func Pages() []PageSize { return pages.All() }

// CustomPageID marks a page that uses Page.CustomW/CustomH.
const CustomPageID = "custom"

const in, mm = 72.0, 72.0 / 25.4

func init() {
	for i, p := range []PageSize{
		{"letter", "US Letter (8.5 × 11 in)", "North America", 8.5 * in, 11 * in},
		{"legal", "US Legal (8.5 × 14 in)", "North America", 8.5 * in, 14 * in},
		{"tabloid", "Tabloid (11 × 17 in)", "North America", 11 * in, 17 * in},
		{"half-letter", "Half Letter (5.5 × 8.5 in)", "North America", 5.5 * in, 8.5 * in},
		{"executive", "Executive (7.25 × 10.5 in)", "North America", 7.25 * in, 10.5 * in},
		{"a3", "A3 (297 × 420 mm)", "ISO", 297 * mm, 420 * mm},
		{"a4", "A4 (210 × 297 mm)", "ISO", 210 * mm, 297 * mm},
		{"a5", "A5 (148 × 210 mm)", "ISO", 148 * mm, 210 * mm},
		{"a6", "A6 (105 × 148 mm)", "ISO", 105 * mm, 148 * mm},
		{"b5", "B5 (176 × 250 mm)", "ISO", 176 * mm, 250 * mm},
		{"photo-4x6", "Photo 4 × 6 in", "Photo", 4 * in, 6 * in},
		{"photo-5x7", "Photo 5 × 7 in", "Photo", 5 * in, 7 * in},
		{"photo-8x10", "Photo 8 × 10 in", "Photo", 8 * in, 10 * in},
		{"super-b", "Super B / A3+ (13 × 19 in)", "Large format", 13 * in, 19 * in},
	} {
		RegisterPage(i*10, p)
	}
}

// Page is the document's paper setting.
type Page struct {
	SizeID     string  `json:"sizeId"`
	Landscape  bool    `json:"landscape"`
	CustomW    float64 `json:"customW"`
	CustomH    float64 `json:"customH"`
	Background string  `json:"background"` // "#rrggbb"; preview/print fill behind stickers
}

// DefaultPage is US Letter, portrait.
func DefaultPage() Page {
	return Page{SizeID: "letter", CustomW: 8.5 * in, CustomH: 11 * in, Background: "#ffffff"}
}

// Size returns the page's width and height in points, honoring orientation.
func (p Page) Size() (w, h float64) {
	w, h = p.CustomW, p.CustomH
	if ps, ok := pages.Get(p.SizeID); ok && p.SizeID != CustomPageID {
		w, h = ps.W, ps.H
	}
	if w < in {
		w = in
	}
	if h < in {
		h = in
	}
	if (p.Landscape && h > w) || (!p.Landscape && w > h && p.SizeID != CustomPageID) {
		w, h = h, w
	}
	return w, h
}
