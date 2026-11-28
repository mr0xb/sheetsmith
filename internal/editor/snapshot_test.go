package editor

import (
	"image/color"
	"path/filepath"
	"testing"
	"time"

	"sheetsmith/internal/autosave"
	"sheetsmith/internal/document"
)

// The autosave lifecycle as the app drives it: edits are autosaved, a
// crashed session's work is restored (dirty, same file), and saving clears
// the autosave.
func TestAutosaveRestoreLifecycle(t *testing.T) {
	dir := t.TempDir()
	img := writePNG(t, dir, "a.png", 20, 20, color.NRGBA{255, 0, 0, 255})
	project := filepath.Join(dir, "p.sheetsmith")
	asDir := filepath.Join(dir, "autosave")
	snap := func(e *Editor) autosave.Snapshot {
		d, p, dirty := e.Snapshot()
		return autosave.Snapshot{Doc: d, Path: p, Dirty: dirty}
	}
	now := time.Now()

	// Session 1: save a project, keep editing, autosave, then "crash".
	e1 := New(nil)
	res := e1.Import([]string{img}, -1)
	if _, err := e1.Save(project); err != nil {
		t.Fatal(err)
	}
	s1 := autosave.Start(asDir, now)
	if wrote, _ := s1.Tick(now, snap(e1)); wrote {
		t.Fatal("autosaved a saved document")
	}
	e1.Rename(res.Added[0], "Renamed")
	e1.Duplicate(res.Added[0], false)
	if wrote, _ := s1.Tick(now.Add(time.Minute), snap(e1)); wrote {
		t.Fatal("wrote on first sight of the change")
	}
	if wrote, err := s1.Tick(now.Add(2*time.Minute), snap(e1)); !wrote || err != nil {
		t.Fatalf("no autosave: %v", err)
	}

	// Session 2 starts and restores it.
	e2 := New(nil)
	s2 := autosave.Start(asDir, now.Add(3*time.Minute))
	list := s2.Recoverable(now.Add(3 * time.Minute))
	if len(list) != 1 || list[0].Name != "p" || list[0].FilePath != project {
		t.Fatalf("recoverable = %+v", list)
	}
	d, m, err := s2.Load(list[0].ID, now.Add(3*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	v := e2.Restore(d, m.FilePath)
	if !v.Dirty || v.FilePath != project || len(v.Stickers) != 2 || v.Stickers[0].Name != "Renamed" || v.CanUndo {
		t.Fatalf("restored view: dirty=%v path=%s stickers=%d undo=%v", v.Dirty, v.FilePath, len(v.Stickers), v.CanUndo)
	}
	// Adopt it: our own autosave first, then drop the old one.
	if err := s2.Flush(now.Add(3*time.Minute), snap(e2)); err != nil {
		t.Fatal(err)
	}
	s2.Discard(list[0].ID)
	if l := autosave.Start(asDir, now).Recoverable(now.Add(4 * time.Minute)); len(l) != 1 || l[0].ID != s2.ID() {
		t.Fatalf("after adopting: %+v", l)
	}

	// Saving clears it; the saved project has the recovered work.
	if _, err := e2.Save(""); err != nil {
		t.Fatal(err)
	}
	s2.Tick(now.Add(5*time.Minute), snap(e2))
	if l := autosave.Start(asDir, now).Recoverable(now.Add(6 * time.Minute)); len(l) != 0 {
		t.Fatalf("autosave left after saving: %+v", l)
	}
	saved, err := document.Load(project)
	if err != nil || len(saved.Stickers) != 2 {
		t.Fatalf("saved project: %v", err)
	}
}
