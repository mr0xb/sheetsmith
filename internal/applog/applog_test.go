package applog

import (
	"log"
	"strings"
	"sync"
	"testing"
)

func msgs(es []Entry) string {
	var s []string
	for _, e := range es {
		s = append(s, e.Msg)
	}
	return strings.Join(s, ",")
}

func TestRingKeepsNewestInOrder(t *testing.T) {
	l := New(3)
	l.SetEcho(nil)
	for _, m := range []string{"a", "b", "c", "d", "e"} {
		l.Add(Info, "go", m)
	}
	es := l.Entries()
	if got := msgs(es); got != "c,d,e" {
		t.Fatalf("entries = %s", got)
	}
	if es[0].Seq != 3 || es[2].Seq != 5 {
		t.Fatalf("seq = %d..%d", es[0].Seq, es[2].Seq)
	}
}

func TestSinkAndEcho(t *testing.T) {
	l := New(10)
	var echo strings.Builder
	l.SetEcho(&echo)
	var got []Entry
	l.SetSink(func(e Entry) { got = append(got, e) })
	l.Add(Warn, "wails", "careful\n")
	if len(got) != 1 || got[0].Level != Warn || got[0].Source != "wails" || got[0].Msg != "careful" {
		t.Fatalf("sink got %+v", got)
	}
	if !strings.Contains(echo.String(), "WARN  [wails] careful\n") {
		t.Fatalf("echo = %q", echo.String())
	}
}

func TestWriterForStdLog(t *testing.T) {
	l := New(10)
	l.SetEcho(nil)
	std := log.New(l.Writer(Info, "go"), "", 0)
	std.Print("one\ntwo")
	std.Print("three")
	if got := msgs(l.Entries()); got != "one,two,three" {
		t.Fatalf("entries = %s", got)
	}
}

// The sink may log (e.g. a failing event emit) without deadlocking.
func TestSinkCanLog(t *testing.T) {
	l := New(10)
	l.SetEcho(nil)
	l.SetSink(func(e Entry) {
		if e.Msg == "first" {
			l.Add(Debug, "go", "from sink")
		}
	})
	l.Add(Info, "go", "first")
	if got := msgs(l.Entries()); got != "first,from sink" {
		t.Fatalf("entries = %s", got)
	}
}

func TestConcurrentAdds(t *testing.T) {
	l := New(50)
	l.SetEcho(nil)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				l.Add(Debug, "go", "x")
			}
		}()
	}
	wg.Wait()
	es := l.Entries()
	if len(es) != 50 || es[49].Seq != 800 {
		t.Fatalf("len %d, last seq %d", len(es), es[len(es)-1].Seq)
	}
	for i := 1; i < len(es); i++ {
		if es[i].Seq != es[i-1].Seq+1 {
			t.Fatalf("out of order at %d", i)
		}
	}
}
