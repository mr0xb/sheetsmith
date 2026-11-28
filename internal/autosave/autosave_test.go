package autosave

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"sheetsmith/internal/document"
)

var t0 = time.Date(2026, 11, 28, 10, 0, 0, 0, time.UTC)

func doc(names ...string) *document.Document {
	d := document.New()
	for i, n := range names {
		s := document.NewSticker("/img/"+n+".png", i)
		s.ID = n
		d.Stickers = append(d.Stickers, s)
	}
	return d
}

func files(t *testing.T, dir string) []string {
	t.Helper()
	entries, _ := os.ReadDir(dir)
	var out []string
	for _, e := range entries {
		out = append(out, e.Name())
	}
	return out
}

func tick(t *testing.T, s *Session, at time.Duration, snap Snapshot) bool {
	t.Helper()
	wrote, err := s.Tick(t0.Add(at), snap)
	if err != nil {
		t.Fatal(err)
	}
	return wrote
}

func TestWritesAfterQuietPeriodOnlyWhenDirty(t *testing.T) {
	dir := t.TempDir()
	s := Start(dir, t0)
	if tick(t, s, 0, Snapshot{Doc: doc("a"), Dirty: false}) || len(files(t, dir)) != 0 {
		t.Fatal("clean document autosaved")
	}
	snap := Snapshot{Doc: doc("a"), Path: "/work/sheet.sheetsmith", Dirty: true}
	if tick(t, s, time.Second, snap) || tick(t, s, 30*time.Second, snap) {
		t.Fatal("wrote before the delay")
	}
	if !tick(t, s, 31*time.Second, snap) {
		t.Fatal("didn't write after the delay")
	}
	if got := files(t, dir); len(got) != 2 {
		t.Fatalf("files = %v", got)
	}
	var m Meta
	b, _ := os.ReadFile(s.metaPath(s.ID()))
	json.Unmarshal(b, &m)
	if m.FilePath != snap.Path || m.Stickers != 1 || !m.SavedAt.Equal(t0.Add(31*time.Second)) || m.PID != os.Getpid() {
		t.Fatalf("meta = %+v", m)
	}
	if tick(t, s, 2*time.Minute, snap) {
		t.Fatal("rewrote an unchanged document")
	}

	// Saving (no unsaved changes) removes the autosave.
	tick(t, s, 3*time.Minute, Snapshot{Doc: snap.Doc, Path: snap.Path, Dirty: false})
	if got := files(t, dir); len(got) != 0 {
		t.Fatalf("after save: %v", got)
	}
}

func TestContinuousEditingStillSaves(t *testing.T) {
	s := Start(t.TempDir(), t0)
	for i := 0; i <= 12; i++ { // a change every 10 s
		names := make([]string, i+1)
		for j := range names {
			names[j] = string(rune('a' + j))
		}
		wrote := tick(t, s, time.Duration(i)*10*time.Second, Snapshot{Doc: doc(names...), Dirty: true})
		if wrote != (i == 12) {
			t.Fatalf("change %d: wrote=%v (want a write once MaxDelay passed)", i, wrote)
		}
	}
}

func TestCloseRemovesFiles(t *testing.T) {
	dir := t.TempDir()
	s := Start(dir, t0)
	if err := s.Flush(t0, Snapshot{Doc: doc("a"), Dirty: true}); err != nil {
		t.Fatal(err)
	}
	if len(files(t, dir)) != 2 {
		t.Fatal("Flush didn't write")
	}
	if err := s.Close(); err != nil || len(files(t, dir)) != 0 {
		t.Fatalf("close: %v %v", err, files(t, dir))
	}
}

func TestHeartbeat(t *testing.T) {
	s := Start(t.TempDir(), t0)
	s.Flush(t0, Snapshot{Doc: doc("a"), Dirty: true})
	snap := Snapshot{Doc: doc("a"), Dirty: true}
	tick(t, s, 10*time.Second, snap)
	if m, _ := s.readMeta(s.ID()); !m.Heartbeat.Equal(t0) {
		t.Fatalf("heartbeat too early: %v", m.Heartbeat)
	}
	tick(t, s, 31*time.Second, snap)
	if m, _ := s.readMeta(s.ID()); !m.Heartbeat.Equal(t0.Add(31 * time.Second)) {
		t.Fatalf("heartbeat not refreshed: %v", m.Heartbeat)
	}
}

func TestRecoverAfterCrash(t *testing.T) {
	dir := t.TempDir()
	crashed := Start(dir, t0)
	crashed.Flush(t0, Snapshot{Doc: doc("cat", "dog"), Path: "/work/Pets.sheetsmith", Dirty: true})
	untitled := Start(dir, t0)
	untitled.Flush(t0.Add(time.Minute), Snapshot{Doc: doc("x"), Dirty: true})
	// (Both "crashed": the sessions are simply never closed.)

	s := Start(dir, t0.Add(time.Hour))
	list := s.Recoverable(t0.Add(time.Hour))
	if len(list) != 2 {
		t.Fatalf("recoverable = %+v", list)
	}
	if list[0].ID != untitled.ID() || list[0].Name != "Untitled" || list[1].Name != "Pets" || list[1].FilePath != "/work/Pets.sheetsmith" || list[1].Stickers != 2 {
		t.Fatalf("recoverable = %+v", list)
	}
	d, m, err := s.Load(crashed.ID(), t0.Add(time.Hour))
	if err != nil || len(d.Stickers) != 2 || d.Stickers[1].ID != "dog" || m.FilePath != "/work/Pets.sheetsmith" {
		t.Fatalf("load: %v %+v", err, d)
	}
	if err := s.Discard(crashed.ID()); err != nil {
		t.Fatal(err)
	}
	if list := s.Recoverable(t0.Add(time.Hour)); len(list) != 1 || list[0].ID != untitled.ID() {
		t.Fatalf("after discard: %+v", list)
	}
	for _, bad := range []string{"", s.ID(), "../x", `a\b`} {
		if s.Discard(bad) == nil {
			t.Errorf("Discard(%q) allowed", bad)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, crashed.ID()+".json")); !os.IsNotExist(err) {
		t.Fatal("discarded meta still there")
	}
}

func TestRunningSessionsAreNotOffered(t *testing.T) {
	dir := t.TempDir()
	other := Start(dir, t0)
	other.meta.PID = 4242 // another process
	other.Flush(t0, Snapshot{Doc: doc("a"), Dirty: true})

	s := Start(dir, t0)
	s.alive = func(pid int) bool { return pid == 4242 }
	if list := s.Recoverable(t0.Add(time.Minute)); len(list) != 0 {
		t.Fatalf("live session offered: %+v", list)
	}
	if _, _, err := s.Load(other.ID(), t0.Add(time.Minute)); err == nil {
		t.Fatal("loaded a live session's autosave")
	}
	// A heartbeat that stopped means the process ID was reused.
	if list := s.Recoverable(t0.Add(StaleAfter + time.Second)); len(list) != 1 {
		t.Fatalf("stale session not offered: %+v", list)
	}
	// A dead process is offered right away (restart right after a crash).
	s.alive = func(int) bool { return false }
	if list := s.Recoverable(t0.Add(time.Second)); len(list) != 1 {
		t.Fatalf("dead session not offered: %+v", list)
	}
	// Our own session is never offered.
	s.Flush(t0, Snapshot{Doc: doc("b"), Dirty: true})
	if list := s.Recoverable(t0.Add(time.Second)); len(list) != 1 || list[0].ID != other.ID() {
		t.Fatalf("own session offered: %+v", list)
	}
}

func TestProcessAlive(t *testing.T) {
	if !processAlive(os.Getpid()) {
		t.Fatal("this process isn't alive?")
	}
}
