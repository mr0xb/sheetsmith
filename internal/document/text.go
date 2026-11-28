package document

import (
	"sheetsmith/internal/adjust"
	"sheetsmith/internal/params"
	"sheetsmith/internal/render"
)

// NewTextSticker creates a text sticker (no source image) named after its text.
func NewTextSticker(t *render.Text, cell int) *Sticker {
	t = t.Clone()
	t.Normalize()
	return &Sticker{
		ID:          adjust.NewID(),
		Name:        render.TextName(t.Text),
		Cell:        cell,
		Transform:   params.Defaults(render.TransformSpecs()),
		Adjustments: []adjust.Instance{},
		Text:        t,
	}
}

// IsText reports whether the sticker is text only (no image).
func (s *Sticker) IsText() bool { return s.Text != nil && s.Source == "" }
