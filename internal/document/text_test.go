package document

import (
	"os"
	"path/filepath"
	"testing"

	"sheetsmith/internal/render"
)

func TestTextStickerRoundTrip(t *testing.T) {
	d := New()
	txt := render.NewText("Jane Doe\r\n12 Main St")
	txt.Font = "Some Font Not Installed Here"
	txt.Style["bold"] = true
	txt.Style["size"] = 11.0
	s := NewTextSticker(txt, 0)
	d.Stickers = append(d.Stickers, s)
	if s.Name != "Jane Doe" || !s.IsText() || s.Text.Text != "Jane Doe\n12 Main St" {
		t.Fatalf("new text sticker: %+v %+v", s, s.Text)
	}

	p := filepath.Join(t.TempDir(), "t.sheetsmith")
	if err := d.Save(p); err != nil {
		t.Fatal(err)
	}
	got, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	g := got.Stickers[0]
	if g.Text == nil || g.Text.Text != s.Text.Text || g.Text.Font != txt.Font {
		t.Fatalf("text after load: %+v", g.Text)
	}
	if !g.Text.Style.Bool("bold", false) || g.Text.Style.Float("size", 0) != 11 || g.Text.Style.String("align", "") != "center" {
		t.Errorf("style after load: %v", g.Text.Style)
	}

	// Clone is deep: editing the copy leaves the original alone.
	c := got.Clone()
	c.Stickers[0].Text.Style["bold"] = false
	c.Stickers[0].Text.Text = "changed"
	if !g.Text.Style.Bool("bold", false) || g.Text.Text == "changed" {
		t.Error("Clone shares the text layer")
	}
}

func TestOldProjectStillLoads(t *testing.T) {
	// A version-1 project from before text stickers.
	old := `{"version":1,"page":{"sizeId":"letter","landscape":false,"customW":0,"customH":0,"background":"#ffffff"},
"layout":{"type":"grid","values":{}},"pages":1,
"stickers":[{"id":"a1","name":"cat.png","source":"/tmp/cat.png","cell":0,"transform":{"zoom":120},"adjustments":[],"rev":3}]}`
	p := filepath.Join(t.TempDir(), "old.sheetsmith")
	os.WriteFile(p, []byte(old), 0o644)
	d, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	s := d.Stickers[0]
	if s.Text != nil || s.IsText() || s.Source != "/tmp/cat.png" || s.Transform.Float("zoom", 0) != 120 {
		t.Errorf("old sticker: %+v", s)
	}

	// A text layer with only some style keys gets defaults for the rest.
	partial := `{"version":1,"page":{"sizeId":"letter"},"layout":{"type":"grid"},"pages":1,
"stickers":[{"id":"b","name":"Hi","source":"","cell":0,"transform":{},"adjustments":[],"text":{"text":"Hi","font":"","style":{"color":"#ff0000","size":"oops"}}}]}`
	os.WriteFile(p, []byte(partial), 0o644)
	d, err = Load(p)
	if err != nil {
		t.Fatal(err)
	}
	tx := d.Stickers[0].Text
	if tx.Font != "Go" || tx.Style.String("color", "") != "#ff0000" || tx.Style.Float("size", 0) != 24 || !tx.Style.Bool("wrap", false) {
		t.Errorf("partial text normalized to %+v", tx)
	}
}
