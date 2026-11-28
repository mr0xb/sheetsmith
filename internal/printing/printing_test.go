package printing

import (
	"reflect"
	"testing"

	"sheetsmith/internal/layout"
)

func TestParsePrinters(t *testing.T) {
	got := parsePrinters("Office\nEPSON_ET_2760_Series\n\n", "system default destination: EPSON_ET_2760_Series\n")
	want := []Printer{{"Office", false}, {"EPSON_ET_2760_Series", true}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if got := parsePrinters("Office\n", "no system default destination\n"); got[0].Default {
		t.Fatal("no default expected")
	}
	if got := parsePrinters("", ""); got == nil || len(got) != 0 {
		t.Fatalf("want empty non-nil list, got %#v", got)
	}
}

func TestParseJob(t *testing.T) {
	if got := parseJob("request id is Office-42 (1 file(s))\n"); got != "Office-42" {
		t.Fatalf("got %q", got)
	}
	if got := parseJob(""); got != "" {
		t.Fatalf("got %q", got)
	}
}

func TestArgs(t *testing.T) {
	got := Args("/tmp/a.pdf", Options{Printer: "Office", Copies: 2, Title: "Sheetsmith - x", Media: "iso_a4_210x297mm"})
	want := []string{"-d", "Office", "-n", "2", "-t", "Sheetsmith - x",
		"-o", "print-scaling=none", "-o", "fit-to-page=false", "-o", "media=iso_a4_210x297mm", "/tmp/a.pdf"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q", got)
	}
	got = Args("/tmp/a.pdf", Options{Printer: "Office", Copies: 1})
	want = []string{"-d", "Office", "-o", "print-scaling=none", "-o", "fit-to-page=false", "/tmp/a.pdf"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q", got)
	}
}

// Every built-in paper size should map to a printer media name.
func TestMediaForEveryPageSize(t *testing.T) {
	for _, p := range layout.Pages() {
		if MediaFor(p.ID) == "" {
			t.Errorf("no PWG media name for page size %q", p.ID)
		}
	}
	if MediaFor(layout.CustomPageID) != "" {
		t.Error("custom size should use the printer default")
	}
}
