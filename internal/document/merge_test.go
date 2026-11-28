package document

import (
	"path/filepath"
	"testing"

	"sheetsmith/internal/merge"
	"sheetsmith/internal/render"
)

func TestMergeFieldsRoundTrip(t *testing.T) {
	d := New()
	tpl := NewTextSticker(render.NewText("{{Name}}"), -1)
	tpl.Merge = &merge.Settings{Path: "/data/a.csv", StartCell: 4, Copies: 0}
	lbl := NewTextSticker(render.NewText("Jane"), 4)
	lbl.MergedFrom = &merge.Origin{Template: tpl.ID, Row: 7}
	d.Stickers = append(d.Stickers, tpl, lbl)
	p := filepath.Join(t.TempDir(), "m.sheetsmith")
	if err := d.Save(p); err != nil {
		t.Fatal(err)
	}
	got, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	m := got.Stickers[0].Merge
	if m == nil || m.Path != "/data/a.csv" || m.StartCell != 4 || m.Copies != 1 || m.Delimiter != "auto" {
		t.Errorf("merge settings after load (normalized): %+v", m)
	}
	if o := got.Stickers[1].MergedFrom; o == nil || o.Template != tpl.ID || o.Row != 7 {
		t.Errorf("origin after load: %+v", o)
	}
	c := got.Clone()
	c.Stickers[0].Merge.Path = "x"
	c.Stickers[1].MergedFrom.Row = 0
	if got.Stickers[0].Merge.Path != "/data/a.csv" || got.Stickers[1].MergedFrom.Row != 7 {
		t.Error("Clone shares merge data")
	}
}
