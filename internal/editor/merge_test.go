package editor

import (
	"context"
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"sheetsmith/internal/document"
	"sheetsmith/internal/merge"
	"sheetsmith/internal/params"
	"sheetsmith/internal/render"
)

func avery5160(t *testing.T, e *Editor) {
	t.Helper()
	if _, err := e.SetLayout(document.LayoutConfig{Type: "labels", Values: params.Values{"template": "avery-5160"}}, Change{}); err != nil {
		t.Fatal(err)
	}
}

func writeCSV(t *testing.T, dir string, rows int) string {
	t.Helper()
	var b strings.Builder
	b.WriteString("Name,Street,Address 2,City\n")
	for i := 1; i <= rows; i++ {
		addr2 := ""
		if i%2 == 0 {
			addr2 = fmt.Sprintf("Apt %d", i)
		}
		fmt.Fprintf(&b, "\"Person %d\",%d Main St,%s,Springfield\n", i, i, addr2)
	}
	p := filepath.Join(dir, "addresses.csv")
	writeFile(t, p, []byte(b.String()))
	return p
}

func TestMergeOntoLabelsWithStartOffset(t *testing.T) {
	dir := t.TempDir()
	csvPath := writeCSV(t, dir, 40)
	e := New(nil)
	avery5160(t, e)

	// A sticker already in cell 5 is kept and skipped.
	keep := e.AddText(5, nil).Added[0]
	tpl := e.AddText(0, nil).Added[0]
	text := "{{Name}}\n{{Street}}\n{{Address 2}}\n{{City}}, IL"
	e.SetText(tpl, *mustText(t, e, tpl, text), Change{})

	req := MergeRequest{Template: tpl, Settings: merge.Settings{Path: csvPath, StartCell: 3}}
	p, err := e.PreviewMerge(req)
	if err != nil {
		t.Fatal(err)
	}
	if p.RowCount != 40 || p.Labels != 40 || p.FirstCell != 3 || p.PerPage != 30 || p.Pages != 2 || len(p.Missing) != 0 || len(p.Warnings) != 0 {
		t.Fatalf("preview %+v", p)
	}
	if p.Samples[0] != "Person 1\n1 Main St\nSpringfield, IL" {
		t.Errorf("sample (empty Address 2 line dropped): %q", p.Samples[0])
	}
	if len(e.State().Stickers) != 2 {
		t.Fatal("preview changed the document")
	}

	res, err := e.Merge(req)
	if err != nil {
		t.Fatal(err)
	}
	v := res.View
	if res.Labels != 40 || v.Pages != 2 || res.Template != tpl {
		t.Fatalf("merge: %d labels, %d pages", res.Labels, v.Pages)
	}
	cells := map[int]string{}
	for _, s := range v.Stickers {
		if s.MergedFrom != nil {
			if prev, dup := cells[s.Cell]; dup {
				t.Fatalf("cell %d used twice (%s)", s.Cell, prev)
			}
			cells[s.Cell] = s.Text.Text
		}
	}
	if _, ok := cells[5]; ok {
		t.Error("merge overwrote the sticker in cell 5")
	}
	for c := 0; c < 3; c++ {
		if _, ok := cells[c]; ok {
			t.Errorf("cell %d before the start offset was used", c)
		}
	}
	// 40 labels from cell 3, skipping 5: cells 3,4,6..43.
	if !strings.HasPrefix(cells[3], "Person 1\n") || !strings.HasPrefix(cells[4], "Person 2\n") || !strings.HasPrefix(cells[6], "Person 3\n") || !strings.HasPrefix(cells[43], "Person 40\n") {
		t.Errorf("placement: 3=%q 4=%q 6=%q 43=%q", cells[3], cells[4], cells[6], cells[43])
	}
	if cells[4] != "Person 2\n2 Main St\nApt 2\nSpringfield, IL" {
		t.Errorf("label 2 = %q", cells[4])
	}
	ts, _ := find(v, tpl)
	ks, _ := find(v, keep)
	if ts.OnSheet || ts.Merge == nil || ts.Merge.Path != csvPath || !ks.OnSheet || ks.Cell != 5 {
		t.Errorf("template on sheet=%v merge=%+v; kept sticker cell %d", ts.OnSheet, ts.Merge, ks.Cell)
	}
	if s := v.Stickers[len(v.Stickers)-1]; s.Name != "Person 40" || s.MergedFrom.Row != 39 {
		t.Errorf("last label %q row %d", s.Name, s.MergedFrom.Row)
	}

	// One undo step removes the whole merge.
	if u := e.Undo(); len(u.Stickers) != 2 {
		t.Errorf("undo left %d stickers", len(u.Stickers))
	}
	e.Redo()

	// Re-merge after editing the data and the template: old labels are
	// replaced, not added to.
	writeCSV(t, dir, 3)
	e.SetText(tpl, *mustText(t, e, tpl, "{{Name}} - {{City}}"), Change{})
	res, err = e.Remerge(v.Stickers[len(v.Stickers)-1].ID) // via a label also works
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, s := range res.View.Stickers {
		if s.MergedFrom != nil {
			n++
			if s.Text.Text != "Person 1 - Springfield" && !strings.HasSuffix(s.Text.Text, "- Springfield") {
				t.Errorf("remerged text %q", s.Text.Text)
			}
		}
	}
	if n != 3 {
		t.Errorf("after remerge %d labels, want 3", n)
	}

	// Exports render merged labels.
	out := &memOutput{}
	if _, err := e.Export(context.Background(), "pdf", params.Values{"dpi": "150"}, out.open, nil); err != nil {
		t.Fatal(err)
	}
}

func mustText(t *testing.T, e *Editor, id, text string) *render.Text {
	t.Helper()
	s, ok := find(e.State(), id)
	if !ok || s.Text == nil {
		t.Fatalf("no text sticker %s", id)
	}
	c := s.Text.Clone()
	c.Text = text
	return c
}

func TestMergeCopiesNewTemplateAndImages(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "img"), 0o755)
	writePNG(t, filepath.Join(dir, "img"), "pen.png", 40, 40, color.NRGBA{0, 0, 255, 255})
	csvPath := filepath.Join(dir, "products.csv")
	writeFile(t, csvPath, []byte("Product,Price,Photo\nPen,$1.50,img/pen.png\nCup,$4.00,img/cup.png\n"))
	e := New(nil)
	avery5160(t, e)

	// No template: one is made from the columns (minus the image column).
	req := MergeRequest{Settings: merge.Settings{Path: csvPath, Copies: 3, ImageColumn: "photo"}}
	p, err := e.PreviewMerge(req)
	if err != nil {
		t.Fatal(err)
	}
	if p.Text != "{{Product}}\n{{Price}}" || p.Labels != 6 {
		t.Fatalf("preview text %q labels %d", p.Text, p.Labels)
	}
	if len(p.Warnings) != 1 || !strings.Contains(p.Warnings[0], "cup.png") {
		t.Errorf("warnings %q", p.Warnings)
	}
	res, err := e.Merge(req)
	if err != nil {
		t.Fatal(err)
	}
	var labels []StickerView
	for _, s := range res.View.Stickers {
		if s.MergedFrom != nil {
			labels = append(labels, s)
		}
	}
	if len(labels) != 6 || labels[0].Cell != 0 || labels[5].Cell != 5 {
		t.Fatalf("labels %d", len(labels))
	}
	for i, s := range labels {
		wantRow := i / 3
		if s.MergedFrom.Row != wantRow {
			t.Errorf("label %d from row %d, want %d", i, s.MergedFrom.Row, wantRow)
		}
	}
	if labels[0].Source != filepath.Join(dir, "img", "pen.png") || labels[0].Text.Text != "Pen\n$1.50" {
		t.Errorf("label 0: source %q text %q", labels[0].Source, labels[0].Text.Text)
	}
	tpl, _ := find(res.View, res.Template)
	if tpl.OnSheet || tpl.Text.Style.String("align", "") != "left" {
		t.Errorf("new template: %+v", tpl)
	}
}

func TestMergeRejectsBadInput(t *testing.T) {
	dir := t.TempDir()
	csvPath := writeCSV(t, dir, 2)
	e := New(nil)
	if _, err := e.Merge(MergeRequest{}); err == nil {
		t.Error("no file should fail")
	}
	e.SetLayout(document.LayoutConfig{Type: "pack"}, Change{})
	if _, err := e.Merge(MergeRequest{Settings: merge.Settings{Path: csvPath}}); err == nil || !strings.Contains(err.Error(), "layout") {
		t.Errorf("item layout: %v", err)
	}
	if len(e.State().Stickers) != 0 {
		t.Error("failed merge changed the document")
	}
	avery5160(t, e)
	if _, err := e.Merge(MergeRequest{Settings: merge.Settings{Path: csvPath, ImageColumn: "Nope"}}); err == nil {
		t.Error("unknown image column should fail")
	}
	p, err := e.PreviewMerge(MergeRequest{Text: ptr("{{Name}} {{Phone}}"), Settings: merge.Settings{Path: csvPath}})
	if err != nil || len(p.Missing) != 1 || p.Missing[0] != "Phone" {
		t.Errorf("missing placeholder: %+v %v", p.Missing, err)
	}
	if _, err := e.Remerge("nope"); err == nil {
		t.Error("remerge of unknown sticker should fail")
	}
}

func ptr[T any](v T) *T { return &v }
