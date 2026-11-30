package main

import (
	"sheetsmith/internal/editor"
	"sheetsmith/internal/fonts"
	"sheetsmith/internal/params"
	"sheetsmith/internal/render"
)

// Text stickers.

func init() {
	// Scan the system fonts in the background so the font list and the
	// first text render don't wait for it.
	go fonts.Default().Families()
}

// TextOptions is what the Text panel needs: the style controls and the fonts.
type TextOptions struct {
	Style       []params.Spec  `json:"style"`
	Fonts       []fonts.Family `json:"fonts"`
	DefaultFont string         `json:"defaultFont"`
}

// TextOptions lists the text style controls and the available font families.
func (a *App) TextOptions() TextOptions {
	return TextOptions{Style: render.TextSpecs(), Fonts: fonts.Default().Families(), DefaultFont: fonts.DefaultFamily}
}

// AddText adds a text sticker in the first empty cell at or after startCell
// (-1 = first empty cell), preferring page, the one the user is looking at
// (-1 = none). Added holds its ID.
func (a *App) AddText(startCell, page int) editor.ImportResult {
	return a.ed.AddTextOnPage(startCell, page, nil)
}

// SetText replaces a sticker's text layer (continuous=true while typing).
func (a *App) SetText(id string, t render.Text, continuous bool) (editor.View, error) {
	return a.ed.SetText(id, t, editor.Change{Continuous: continuous})
}
