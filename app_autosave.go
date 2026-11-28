package main

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"

	"sheetsmith/internal/applog"
	"sheetsmith/internal/autosave"
	"sheetsmith/internal/editor"
	"sheetsmith/internal/userdata"
)

// Autosave and crash recovery (see internal/autosave). While the document
// has unsaved changes it is copied to autosave/ in the config folder; on
// the next start the UI offers to restore work from a session that didn't
// quit normally (RecoverableAutosaves).
//
// SHEETSMITH_AUTOSAVE_DELAY (a Go duration such as "2s") shortens the
// delay after the last change, for testing.

type autosaveLoop struct {
	session *autosave.Session
	stop    chan struct{}
	done    chan struct{}
	once    sync.Once
}

func (a *App) startAutosave() {
	dir, err := userdata.Dir()
	if err != nil {
		applog.Warnf("autosave: off, no config folder: %v", err)
		return
	}
	s := autosave.Start(filepath.Join(dir, "autosave"), time.Now())
	every := 5 * time.Second
	if v, err := time.ParseDuration(os.Getenv("SHEETSMITH_AUTOSAVE_DELAY")); err == nil && v > 0 {
		s.Delay, s.MaxDelay = v, 4*v
		every = min(every, max(v/2, 250*time.Millisecond))
	}
	l := &a.autosave
	l.session, l.stop, l.done = s, make(chan struct{}), make(chan struct{})
	go a.runAutosave(every)
}

func (a *App) runAutosave(every time.Duration) {
	l := &a.autosave
	defer close(l.done)
	t := time.NewTicker(every)
	defer t.Stop()
	failing := false
	for {
		select {
		case <-l.stop:
			return
		case now := <-t.C:
			wrote, err := l.session.Tick(now, a.snapshot())
			switch {
			case err != nil && !failing:
				applog.Errorf("autosave: %v", err) // reported once until it works again
				failing = true
			case err == nil:
				failing = false
			}
			if wrote {
				applog.Debugf("autosave: saved unsaved changes")
			}
		}
	}
}

func (a *App) snapshot() autosave.Snapshot {
	d, p, dirty := a.ed.Snapshot()
	return autosave.Snapshot{Doc: d, Path: p, Dirty: dirty}
}

// stopAutosave ends the session on a normal quit, removing its autosave:
// by then the user has saved, or chosen to quit without saving.
func (a *App) stopAutosave() {
	l := &a.autosave
	if l.session == nil {
		return
	}
	l.once.Do(func() {
		close(l.stop)
		<-l.done
		if err := l.session.Close(); err != nil {
			applog.Warnf("autosave: cleanup failed: %v", err)
		}
	})
}

// RecoverableAutosaves lists unsaved work left by sessions that ended
// abnormally (a crash, or the app being killed), newest first.
func (a *App) RecoverableAutosaves() []autosave.Recoverable {
	if a.autosave.session == nil {
		return []autosave.Recoverable{}
	}
	list := a.autosave.session.Recoverable(time.Now())
	if len(list) > 0 {
		applog.Infof("autosave: %d unsaved document(s) from a session that didn't quit normally", len(list))
	}
	return list
}

// RestoreAutosave opens recovered work as the current document: unsaved,
// with its project's file name if it had one. The recovered copy becomes
// this session's autosave, so it isn't lost if the app stops again.
func (a *App) RestoreAutosave(id string) (editor.View, error) {
	s := a.autosave.session
	if s == nil {
		return a.ed.State(), errors.New("autosave is unavailable")
	}
	d, m, err := s.Load(id, time.Now())
	if err != nil {
		applog.Errorf("autosave: restoring %s failed: %v", id, err)
		return a.ed.State(), err
	}
	v := a.ed.Restore(d, m.FilePath)
	if err := s.Flush(time.Now(), a.snapshot()); err != nil {
		applog.Warnf("autosave: %v", err)
	} else if err := s.Discard(id); err != nil {
		applog.Warnf("autosave: %v", err)
	}
	applog.Infof("autosave: restored %d sticker(s) saved %s (%s)", len(d.Stickers), m.SavedAt.Local().Format(time.DateTime), nameOr(m.FilePath, "Untitled"))
	return v, nil
}

// DiscardAutosave deletes recovered work the user doesn't want.
func (a *App) DiscardAutosave(id string) error {
	if a.autosave.session == nil {
		return nil
	}
	if err := a.autosave.session.Discard(id); err != nil {
		return err
	}
	applog.Infof("autosave: discarded %s", id)
	return nil
}
