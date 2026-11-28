package pdfdoc

import (
	"bytes"
	"math"
	"reflect"
	"strings"
	"testing"
)

func TestTextWidth(t *testing.T) {
	// H 722 + e 556 + l 222 + l 222 + o 556 = 2278/1000 em.
	if w := TextWidth(Helvetica, 10, "Hello"); math.Abs(w-22.78) > 1e-9 {
		t.Fatalf("Helvetica width %v", w)
	}
	if w := TextWidth(HelveticaBold, 10, "Hello"); math.Abs(w-(722+556+278+278+611)/100.0) > 1e-9 {
		t.Fatalf("bold width %v", w)
	}
	if w := TextWidth(Helvetica, 1, "×"); math.Abs(w-0.584) > 1e-9 {
		t.Fatalf("× width %v", w)
	}
}

func TestWrap(t *testing.T) {
	maxW := TextWidth(Helvetica, 10, "aaa bbb")
	got := Wrap(Helvetica, 10, maxW, "aaa bbb ccc\nddd")
	want := []string{"aaa bbb", "ccc", "ddd"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q", got)
	}
}

func TestTextOps(t *testing.T) {
	d := New()
	p := d.AddPage(200, 100)
	p.Text(10, 20, Helvetica, 8, Left, false, 0, 0, 0, "a (b) \\ 25.4 mm × 1 in")
	p.Text(100, 50, HelveticaBold, 10, Center, false, 255, 0, 0, "Hi")
	p.Text(30, 60, Helvetica, 10, Left, true, 0, 0, 0, "up")
	ops := p.ops.String()
	for _, want := range []string{
		"BT /F1 8 Tf 1 0 0 1 10 80 Tm (a \\(b\\) \\\\ 25.4 mm \\327 1 in) Tj ET",
		"1 0 0 rg BT /F2 10 Tf 1 0 0 1 " + num(100-TextWidth(HelveticaBold, 10, "Hi")/2) + " 50 Tm (Hi) Tj ET",
		"/F1 10 Tf 0 1 -1 0 30 40 Tm (up) Tj",
	} {
		if !strings.Contains(ops, want) {
			t.Errorf("ops missing %q in:\n%s", want, ops)
		}
	}
	p.Finish()
	var buf bytes.Buffer
	d.WriteTo(&buf)
	out := buf.String()
	for _, want := range []string{"/BaseFont /Helvetica /Encoding /WinAnsiEncoding", "/BaseFont /Helvetica-Bold", "/Font << "} {
		if !strings.Contains(out, want) {
			t.Errorf("document missing %q", want)
		}
	}
	// A second page reuses the document's font objects.
	p2 := d.AddPage(10, 10)
	p2.Text(0, 5, Helvetica, 5, Left, false, 0, 0, 0, "x")
	p2.Finish()
	buf.Reset()
	d.WriteTo(&buf)
	if n := strings.Count(buf.String(), "/BaseFont /Helvetica "); n != 1 {
		t.Fatalf("Helvetica defined %d times", n)
	}
}

func TestCircleAndFill(t *testing.T) {
	p := New().AddPage(100, 100)
	p.BeginPath().Circle(50, 50, 10).Fill(0, 0, 0)
	ops := p.ops.String()
	if !strings.HasPrefix(ops, "q 0 0 0 rg 60 50 m ") || !strings.HasSuffix(ops, "h f Q\n") {
		t.Fatalf("ops %q", ops)
	}
}
