package editor

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"sheetsmith/internal/adjust"
	"sheetsmith/internal/document"
	"sheetsmith/internal/formats"
	"sheetsmith/internal/merge"
	"sheetsmith/internal/render"
)

// Mail merge: one label per data row, made from a template sticker whose
// text has {{placeholders}}.
//
// Merging creates ordinary stickers, so every label can still be edited,
// moved or deleted, and exports, die-cut and the canvas need nothing new.
// The template keeps the merge settings and each label remembers its
// template and row, so Remerge regenerates the labels after the template
// or the data changes (replacing the old ones).

// MergeRequest describes a merge.
type MergeRequest struct {
	// Template is the template sticker's ID (or one of its merged labels).
	// Empty creates a new text template, one line per column.
	Template string `json:"template"`
	// Text, if set, replaces the template's text first.
	Text *string `json:"text,omitempty"`
	merge.Settings
}

// MergePreview is what the merge dialog shows before merging.
type MergePreview struct {
	Columns      []string   `json:"columns"`
	Rows         [][]string `json:"rows"` // the first few rows
	RowCount     int        `json:"rowCount"`
	Delimiter    string     `json:"delimiter"`
	HasHeader    bool       `json:"hasHeader"`
	Encoding     string     `json:"encoding"`
	Text         string     `json:"text"` // the template text that will be used
	Placeholders []string   `json:"placeholders"`
	Missing      []string   `json:"missing"` // placeholders with no column
	Samples      []string   `json:"samples"` // the first labels' text
	Labels       int        `json:"labels"`
	FirstCell    int        `json:"firstCell"`
	LastCell     int        `json:"lastCell"`
	Pages        int        `json:"pages"`   // pages after merging
	PerPage      int        `json:"perPage"` // labels per page
	Warnings     []string   `json:"warnings"`
}

// MergeResult reports a finished merge.
type MergeResult struct {
	View     View     `json:"view"`
	Template string   `json:"template"`
	Labels   int      `json:"labels"`
	Warnings []string `json:"warnings"`
}

const previewRows = 6

// PreviewMerge reads the data file and works out what a merge would do,
// without changing the document.
func (e *Editor) PreviewMerge(req MergeRequest) (MergePreview, error) {
	req.Normalize()
	t, err := readTable(req.Settings)
	if err != nil {
		return MergePreview{}, err
	}
	e.mu.Lock()
	d := e.doc.Clone()
	e.mu.Unlock()
	p := MergePreview{
		Columns: t.Columns, Rows: t.Rows[:min(len(t.Rows), previewRows)], RowCount: len(t.Rows),
		Delimiter: t.Delimiter, HasHeader: t.HasHeader, Encoding: t.Encoding,
		Placeholders: []string{}, Missing: []string{}, Samples: []string{}, Warnings: []string{},
	}
	res, err := e.applyMerge(d, req, t)
	if res.template != nil && res.template.Text != nil {
		p.Text = res.template.Text.Text
		p.Placeholders = append(p.Placeholders, merge.Placeholders(p.Text)...)
		p.Missing = append(p.Missing, t.Missing(p.Text)...)
	}
	if err != nil {
		p.Warnings = append(p.Warnings, err.Error())
		return p, nil // the dialog shows why it can't merge yet
	}
	p.Warnings = append(p.Warnings, res.warnings...)
	p.Labels = len(res.created)
	p.PerPage = e.arrange(d).PerPage
	p.Pages = d.Pages
	p.FirstCell, p.LastCell = -1, -1
	for i, s := range res.created {
		if i < 3 {
			p.Samples = append(p.Samples, s.Text.Text)
		}
		if p.FirstCell < 0 || s.Cell < p.FirstCell {
			p.FirstCell = s.Cell
		}
		p.LastCell = max(p.LastCell, s.Cell)
	}
	return p, nil
}

// Merge creates the labels (one undo step), replacing any made earlier
// from the same template.
func (e *Editor) Merge(req MergeRequest) (MergeResult, error) {
	req.Normalize()
	t, err := readTable(req.Settings)
	if err != nil {
		return MergeResult{View: e.State()}, err
	}
	var res mergeOutcome
	view, err := e.mutate(Change{}, func(d *document.Document) error {
		res, err = e.applyMerge(d, req, t)
		return err
	})
	out := MergeResult{View: view, Labels: len(res.created), Warnings: res.warnings}
	if err != nil {
		return out, err
	}
	out.Template = res.template.ID
	for _, s := range res.created {
		if s.Source != "" {
			e.sources.get(s.Source) // start loading row images
		}
	}
	return out, nil
}

// Remerge regenerates a template's labels from its saved settings (after
// editing the template or the data file).
func (e *Editor) Remerge(id string) (MergeResult, error) {
	e.mu.Lock()
	s, ok := e.doc.Sticker(id)
	var req MergeRequest
	if ok && s.MergedFrom != nil {
		id = s.MergedFrom.Template
		s, ok = e.doc.Sticker(id)
	}
	if ok && s.Merge != nil {
		req = MergeRequest{Template: id, Settings: *s.Merge}
	}
	e.mu.Unlock()
	if !ok || req.Template == "" {
		return MergeResult{View: e.State()}, errors.New("that sticker isn't a mail merge template")
	}
	return e.Merge(req)
}

func readTable(s merge.Settings) (*merge.Table, error) {
	if strings.TrimSpace(s.Path) == "" {
		return nil, errors.New("choose a CSV or TSV file")
	}
	return merge.ReadFile(s.Path, s.Options)
}

type mergeOutcome struct {
	template *document.Sticker
	created  []*document.Sticker
	warnings []string
}

// applyMerge does the merge on d: it finds (or makes) the template, takes
// it off the sheet, removes its earlier labels and adds one per row and copy,
// filling empty cells from StartCell on and adding pages as needed.
func (e *Editor) applyMerge(d *document.Document, req MergeRequest, t *merge.Table) (mergeOutcome, error) {
	var out mergeOutcome
	imageCol := -1
	if req.ImageColumn != "" {
		if imageCol = t.Column(req.ImageColumn); imageCol < 0 {
			return out, fmt.Errorf("there is no column named %q", req.ImageColumn)
		}
	}

	// The template.
	var tpl *document.Sticker
	if req.Template != "" {
		s, ok := d.Sticker(req.Template)
		if ok && s.MergedFrom != nil {
			s, ok = d.Sticker(s.MergedFrom.Template)
		}
		if !ok {
			return out, errors.New("the template sticker no longer exists")
		}
		tpl = s
		if req.Text != nil {
			if tpl.Text == nil {
				tpl.Text = render.NewText("")
			}
			tpl.Text.Text = *req.Text
		}
		if tpl.Text == nil {
			return out, errors.New("the template needs text with {{placeholders}}")
		}
	} else {
		skip := ""
		if imageCol >= 0 {
			skip = t.Columns[imageCol]
		}
		text := t.DefaultTemplate(skip)
		if req.Text != nil {
			text = *req.Text
		}
		txt := render.NewText(text)
		txt.Style["align"] = "left"
		txt.Style["size"] = 12.0
		txt.Style["padding"] = 6.0
		tpl = document.NewTextSticker(txt, -1)
		tpl.Name = "Mail merge template"
		d.Stickers = append(d.Stickers, tpl)
	}
	out.template = tpl
	tpl.Text.Normalize()
	if d.IsItemLayout() {
		return out, errors.New("mail merge fills cells: switch to a grid, honeycomb or label-sheet layout")
	}
	if strings.TrimSpace(tpl.Text.Text) == "" && imageCol < 0 {
		return out, errors.New("the template's text is empty: add {{placeholders}} for the columns")
	}
	if len(t.Rows) == 0 {
		return out, errors.New("the file has column names but no rows")
	}

	// Replace the labels from an earlier merge with this template.
	kept := d.Stickers[:0]
	for _, s := range d.Stickers {
		if s.MergedFrom == nil || s.MergedFrom.Template != tpl.ID {
			kept = append(kept, s)
		}
	}
	d.Stickers = kept
	settings := req.Settings
	tpl.Merge, tpl.MergedFrom = &settings, nil
	tpl.Cell = -1 // the template itself isn't printed

	per := e.arrange(d).PerPage
	if per <= 0 {
		return out, errors.New("this layout has no cells")
	}
	if need := req.StartCell + len(t.Rows)*req.Copies; need > maxPages*per {
		return out, fmt.Errorf("%d labels need more than %d pages", len(t.Rows)*req.Copies, maxPages)
	}
	used := map[int]bool{}
	for _, s := range d.Stickers {
		if s.Cell >= 0 {
			used[s.Cell] = true
		}
	}
	cursor := req.StartCell
	nextCell := func() (int, error) {
		for ; used[cursor]; cursor++ {
		}
		for cursor >= per*d.Pages {
			if d.Pages >= maxPages {
				return -1, fmt.Errorf("the labels need more than %d pages", maxPages)
			}
			d.Pages++
		}
		used[cursor] = true
		return cursor, nil
	}

	dir := filepath.Dir(req.Path)
	var missingImages []string
	empty := 0
	for ri, row := range t.Rows {
		text := t.Fill(tpl.Text.Text, row, req.KeepEmptyLines)
		source := tpl.Source
		if imageCol >= 0 {
			if v := strings.TrimSpace(row[imageCol]); v != "" {
				if !filepath.IsAbs(v) {
					v = filepath.Join(dir, v)
				}
				source = v
				if _, err := os.Stat(v); err != nil || !formats.Supported(v) {
					missingImages = append(missingImages, filepath.Base(v))
				}
			}
		}
		if strings.TrimSpace(text) == "" && source == "" {
			empty++
		}
		for range req.Copies {
			cell, err := nextCell()
			if err != nil {
				return out, err
			}
			s := &document.Sticker{
				ID:          adjust.NewID(),
				Name:        labelName(text, source, ri),
				Source:      source,
				Cell:        cell,
				Transform:   tpl.Transform.Clone(),
				Adjustments: adjust.Clone(tpl.Adjustments, true),
				Text:        tpl.Text.Clone(),
				MergedFrom:  &merge.Origin{Template: tpl.ID, Row: ri},
			}
			s.Text.Text = text
			if tpl.Size != nil {
				sz := *tpl.Size
				s.Size = &sz
			}
			d.Stickers = append(d.Stickers, s)
			out.created = append(out.created, s)
		}
	}

	if m := t.Missing(tpl.Text.Text); len(m) > 0 {
		out.warnings = append(out.warnings, fmt.Sprintf("No column matches {{%s}}; it will be left empty.", strings.Join(m, "}}, {{")))
	}
	if n := len(missingImages); n > 0 {
		out.warnings = append(out.warnings, fmt.Sprintf("%d image file(s) not found or not supported, e.g. %s.", n, missingImages[0]))
	}
	if empty > 0 {
		out.warnings = append(out.warnings, fmt.Sprintf("%d label(s) come out empty.", empty))
	}
	return out, nil
}

// labelName names a merged label after its first line of text.
func labelName(text, source string, row int) string {
	if strings.TrimSpace(text) != "" {
		return render.TextName(text)
	}
	if source != "" {
		return filepath.Base(source)
	}
	return fmt.Sprintf("Row %d", row+1)
}
