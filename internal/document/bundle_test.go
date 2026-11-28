package document

import (
	"archive/zip"
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFile(t *testing.T, path, content string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestBundleRoundTrip(t *testing.T) {
	dir := t.TempDir()
	a := writeFile(t, filepath.Join(dir, "art", "cat.png"), "cat pixels")
	b := writeFile(t, filepath.Join(dir, "other", "dog.svg"), "<svg/>")
	d := New()
	d.Stickers = []*Sticker{NewSticker(a, 0), NewSticker(a, 1), NewSticker(b, 2)}
	d.Stickers[1].Name = "Cat copy"
	bundle := filepath.Join(dir, "out", "sheet.sheetsmith")
	os.MkdirAll(filepath.Dir(bundle), 0o755)
	if err := d.SaveBundle(bundle); err != nil {
		t.Fatal(err)
	}
	if d.Stickers[0].RelSource != "" {
		t.Fatal("SaveBundle changed the document in memory")
	}
	if !IsBundle(bundle) {
		t.Fatal("IsBundle = false")
	}

	// The images are stored once each.
	zr, err := zip.OpenReader(bundle)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range zr.File {
		names = append(names, f.Name)
	}
	zr.Close()
	if len(names) != 4 || names[0] != "manifest.json" || names[1] != "project.json" {
		t.Fatalf("entries = %v", names)
	}

	// Opening works without the originals.
	os.RemoveAll(filepath.Join(dir, "art"))
	os.RemoveAll(filepath.Join(dir, "other"))
	cache := filepath.Join(dir, "cache")
	got, isBundle, err := Open(bundle, cache)
	if err != nil || !isBundle {
		t.Fatalf("Open: bundle=%v err=%v", isBundle, err)
	}
	if len(got.Stickers) != 3 || got.Stickers[1].Name != "Cat copy" {
		t.Fatalf("stickers = %+v", got.Stickers)
	}
	for i, want := range []string{"cat pixels", "cat pixels", "<svg/>"} {
		s := got.Stickers[i]
		if !strings.HasPrefix(s.Source, cache) || s.RelSource != "" {
			t.Fatalf("sticker %d: source %q rel %q", i, s.Source, s.RelSource)
		}
		if c, err := os.ReadFile(s.Source); err != nil || string(c) != want {
			t.Fatalf("sticker %d content %q, %v", i, c, err)
		}
	}
	if got.Stickers[0].Source != got.Stickers[1].Source {
		t.Fatal("shared image extracted twice")
	}
	if filepath.Base(got.Stickers[2].Source)[17:] != "dog.svg" {
		t.Fatalf("extracted name %q", filepath.Base(got.Stickers[2].Source))
	}

	// Re-saving the opened bundle (images now in the cache) and opening it
	// again gives the same images, extracted to the same files.
	if err := got.SaveBundle(bundle); err != nil {
		t.Fatal(err)
	}
	again, err := LoadBundle(bundle, cache)
	if err != nil {
		t.Fatal(err)
	}
	if again.Stickers[2].Source != got.Stickers[2].Source {
		t.Fatalf("cache path changed: %s vs %s", again.Stickers[2].Source, got.Stickers[2].Source)
	}
}

func TestSaveBundleRefusesMissingImages(t *testing.T) {
	dir := t.TempDir()
	ok := writeFile(t, filepath.Join(dir, "ok.png"), "x")
	d := New()
	d.Stickers = []*Sticker{NewSticker(ok, 0), NewSticker(filepath.Join(dir, "gone.png"), 1)}
	out := filepath.Join(dir, "b.sheetsmith")
	err := d.SaveBundle(out)
	var missing *MissingImagesError
	if !errors.As(err, &missing) || len(missing.Paths) != 1 || !strings.Contains(err.Error(), "gone.png") {
		t.Fatalf("err = %v", err)
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatal("a bundle was written anyway")
	}
}

func TestOpenPlainProject(t *testing.T) {
	dir := t.TempDir()
	img := writeFile(t, filepath.Join(dir, "a.png"), "x")
	d := New()
	d.Stickers = []*Sticker{NewSticker(img, 0)}
	p := filepath.Join(dir, "p.sheetsmith")
	if err := d.Save(p); err != nil {
		t.Fatal(err)
	}
	got, isBundle, err := Open(p, filepath.Join(dir, "cache"))
	if err != nil || isBundle || got.Stickers[0].Source != img {
		t.Fatalf("bundle=%v err=%v doc=%+v", isBundle, err, got)
	}
}

func zipWith(t *testing.T, path string, entries map[string]string) {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, name := range []string{"manifest.json", "project.json", "images/../../evil.png"} {
		if c, ok := entries[name]; ok {
			w, _ := zw.Create(name)
			w.Write([]byte(c))
		}
	}
	zw.Close()
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLoadBundleRejectsBadArchives(t *testing.T) {
	dir := t.TempDir()
	cache := filepath.Join(dir, "cache")
	manifest := `{"format":"sheetsmith-bundle","version":1}`
	project := `{"version":1,"stickers":[{"id":"a","source":"/x/evil.png","relSource":"images/../../evil.png","cell":0}]}`
	cases := []struct {
		name    string
		entries map[string]string
		want    string
	}{
		{"not ours", map[string]string{"project.json": project}, "not a Sheetsmith bundle"},
		{"newer layout", map[string]string{"manifest.json": `{"format":"sheetsmith-bundle","version":99}`, "project.json": project}, "newer version"},
		{"newer project", map[string]string{"manifest.json": manifest, "project.json": `{"version":99}`}, "newer version"},
		{"no project", map[string]string{"manifest.json": manifest}, "no project inside"},
		{"path escape", map[string]string{"manifest.json": manifest, "project.json": project, "images/../../evil.png": "x"}, "unexpected file name"},
	}
	for _, c := range cases {
		p := filepath.Join(dir, strings.ReplaceAll(c.name, " ", "-")+".sheetsmith")
		zipWith(t, p, c.entries)
		_, err := LoadBundle(p, cache)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v, want %q", c.name, err, c.want)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "evil.png")); !os.IsNotExist(err) {
		t.Fatal("an entry was written outside the cache")
	}
}
