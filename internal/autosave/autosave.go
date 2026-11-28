// Package autosave keeps a copy of the open document with unsaved changes
// in the user's config folder (autosave/), so the work survives a crash, a
// kill or a power cut, and offers it back on the next start.
//
// Each running app is a session with its own pair of files:
//
//	<id>.sheetsmith  the document, as JSON (like a project file)
//	<id>.json        Meta: when it was saved, which project it belongs to,
//	                 the session's process ID and a heartbeat
//
// The document is written some seconds after the last change (Delay), or at
// the latest MaxDelay after the first unsaved change, and only while there
// are unsaved changes. Saving, starting a new sheet or opening another one
// (anything that leaves no unsaved changes) removes the files, and so does
// quitting normally (Close). Files left behind therefore come from a
// session that ended abnormally, unless that session is still running:
// sessions whose process is alive and whose heartbeat is recent are left
// alone, so two open windows don't offer each other's work.
package autosave

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"sheetsmith/internal/document"
	"sheetsmith/internal/fsutil"
)

// Timing defaults. Session fields can override them (tests, and the
// SHEETSMITH_AUTOSAVE_DELAY environment variable in the app).
const (
	// Delay after the last change before writing.
	Delay = 30 * time.Second
	// MaxDelay caps how long continuous editing can postpone a write.
	MaxDelay = 2 * time.Minute
	// HeartbeatEvery is how often a session with an autosave refreshes
	// its Meta, to show it is still running.
	HeartbeatEvery = 30 * time.Second
	// StaleAfter: a session whose heartbeat is older than this is treated
	// as ended even if a process with its ID exists (the ID was reused).
	StaleAfter = 3 * HeartbeatEvery
)

// Meta describes one session's autosave.
type Meta struct {
	ID        string    `json:"id"`
	PID       int       `json:"pid"`
	Started   time.Time `json:"started"`
	Heartbeat time.Time `json:"heartbeat"`
	// SavedAt is when the document was last written.
	SavedAt time.Time `json:"savedAt"`
	// FilePath is the project the document belongs to ("" = never saved).
	FilePath string `json:"filePath"`
	Stickers int    `json:"stickers"`
}

// Snapshot is the editor state the session saves.
type Snapshot struct {
	Doc   *document.Document
	Path  string
	Dirty bool
}

// Session is this app's autosave. Its methods are safe for concurrent use.
type Session struct {
	Delay, MaxDelay, HeartbeatEvery, StaleAfter time.Duration
	// alive reports whether a process exists (swappable in tests).
	alive func(pid int) bool

	mu   sync.Mutex
	dir  string
	meta Meta
	// observed is the last snapshot seen, and when it changed.
	observed  []byte
	changedAt time.Time
	// pendingSince is when the first change not yet written was seen.
	pendingSince time.Time
	// written is what the document file holds (nil = no files).
	written []byte
}

// Start begins a session storing its files in dir.
func Start(dir string, now time.Time) *Session {
	b := make([]byte, 6)
	rand.Read(b)
	id := now.UTC().Format("20060102-150405") + "-" + hex.EncodeToString(b)
	return &Session{
		Delay: Delay, MaxDelay: MaxDelay, HeartbeatEvery: HeartbeatEvery, StaleAfter: StaleAfter,
		alive: processAlive,
		dir:   dir,
		meta:  Meta{ID: id, PID: os.Getpid(), Started: now},
	}
}

// ID identifies this session.
func (s *Session) ID() string { return s.meta.ID }

func (s *Session) docPath(id string) string {
	return filepath.Join(s.dir, id+"."+document.FileExtension)
}
func (s *Session) metaPath(id string) string { return filepath.Join(s.dir, id+".json") }

// Tick looks at the editor state and writes, refreshes or removes this
// session's autosave as needed. Call it every few seconds. It reports
// whether the document was written.
func (s *Session) Tick(now time.Time, snap Snapshot) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !snap.Dirty || snap.Doc == nil {
		s.observed, s.pendingSince = nil, time.Time{}
		return false, s.clearLocked()
	}
	data, err := encode(snap)
	if err != nil {
		return false, err
	}
	if !bytes.Equal(data, s.observed) {
		s.observed, s.changedAt = data, now
		if s.pendingSince.IsZero() {
			s.pendingSince = now
		}
	}
	if bytes.Equal(data, s.written) {
		s.pendingSince = time.Time{}
		return false, s.heartbeatLocked(now)
	}
	if now.Sub(s.changedAt) < s.Delay && now.Sub(s.pendingSince) < s.MaxDelay {
		return false, s.heartbeatLocked(now)
	}
	return true, s.writeLocked(now, snap, data)
}

// Flush writes the snapshot now if it has unsaved changes (e.g. right
// after restoring another session's work), or clears the autosave if not.
func (s *Session) Flush(now time.Time, snap Snapshot) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !snap.Dirty || snap.Doc == nil {
		return s.clearLocked()
	}
	data, err := encode(snap)
	if err != nil {
		return err
	}
	s.observed, s.changedAt = data, now
	return s.writeLocked(now, snap, data)
}

// encode is what gets compared to detect changes: the document and its path.
func encode(snap Snapshot) ([]byte, error) {
	b, err := json.MarshalIndent(snap.Doc, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, "\n"+snap.Path...), nil
}

func (s *Session) writeLocked(now time.Time, snap Snapshot, data []byte) error {
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return err
	}
	doc := data[:bytes.LastIndexByte(data, '\n')]
	if err := fsutil.WriteFileAtomic(s.docPath(s.meta.ID), doc); err != nil {
		return err
	}
	s.meta.SavedAt, s.meta.Heartbeat = now, now
	s.meta.FilePath, s.meta.Stickers = snap.Path, len(snap.Doc.Stickers)
	if err := s.writeMetaLocked(); err != nil {
		return err
	}
	s.written, s.pendingSince = data, time.Time{}
	return nil
}

func (s *Session) writeMetaLocked() error {
	b, err := json.MarshalIndent(s.meta, "", "  ")
	if err != nil {
		return err
	}
	return fsutil.WriteFileAtomic(s.metaPath(s.meta.ID), b)
}

func (s *Session) heartbeatLocked(now time.Time) error {
	if s.written == nil || now.Sub(s.meta.Heartbeat) < s.HeartbeatEvery {
		return nil
	}
	s.meta.Heartbeat = now
	return s.writeMetaLocked()
}

func (s *Session) clearLocked() error {
	if s.written == nil {
		return nil
	}
	s.written = nil
	return removeFiles(s.docPath(s.meta.ID), s.metaPath(s.meta.ID))
}

// Close ends the session normally, removing its autosave.
func (s *Session) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.clearLocked()
}

// Recoverable is unsaved work left by a session that ended abnormally.
type Recoverable struct {
	ID       string    `json:"id"`
	SavedAt  time.Time `json:"savedAt"`
	FilePath string    `json:"filePath"`
	// Name is the project's file name without extension, or "Untitled".
	Name     string `json:"name"`
	Stickers int    `json:"stickers"`
}

// Recoverable lists other sessions' autosaves whose session has ended,
// newest first.
func (s *Session) Recoverable(now time.Time) []Recoverable {
	out := []Recoverable{}
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return out
	}
	for _, en := range entries {
		id, ok := strings.CutSuffix(en.Name(), ".json")
		if !ok || id == s.meta.ID {
			continue
		}
		m, err := s.readMeta(id)
		if err != nil || !s.ended(m, now) {
			continue
		}
		if _, err := os.Stat(s.docPath(id)); err != nil {
			continue
		}
		name := "Untitled"
		if m.FilePath != "" {
			name = strings.TrimSuffix(filepath.Base(m.FilePath), filepath.Ext(m.FilePath))
		}
		out = append(out, Recoverable{ID: id, SavedAt: m.SavedAt, FilePath: m.FilePath, Name: name, Stickers: m.Stickers})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].SavedAt.After(out[j].SavedAt) })
	return out
}

// ended reports whether a session is over: it isn't running in a live
// process, or it stopped sending heartbeats.
func (s *Session) ended(m Meta, now time.Time) bool {
	if m.PID == os.Getpid() || m.PID <= 0 { // our PID belongs to us now
		return true
	}
	return now.Sub(m.Heartbeat) > s.StaleAfter || !s.alive(m.PID)
}

func (s *Session) readMeta(id string) (Meta, error) {
	var m Meta
	b, err := os.ReadFile(s.metaPath(id))
	if err != nil {
		return m, err
	}
	if err := json.Unmarshal(b, &m); err != nil {
		return m, err
	}
	if m.ID != id {
		return m, errors.New("autosave metadata doesn't match its file name")
	}
	return m, nil
}

// Load reads another session's autosaved document. Only ended sessions
// can be loaded.
func (s *Session) Load(id string, now time.Time) (*document.Document, Meta, error) {
	m, err := s.readMeta(id)
	if err != nil {
		return nil, m, fmt.Errorf("that autosave is gone: %w", err)
	}
	if id == s.meta.ID || !s.ended(m, now) {
		return nil, m, errors.New("that autosave belongs to a window that is still open")
	}
	d, err := document.Load(s.docPath(id))
	return d, m, err
}

// Discard deletes another session's autosave.
func (s *Session) Discard(id string) error {
	if id == "" || id == s.meta.ID || strings.ContainsAny(id, `/\`) || strings.Contains(id, "..") {
		return errors.New("invalid autosave")
	}
	return removeFiles(s.docPath(id), s.metaPath(id))
}

func removeFiles(paths ...string) error {
	var errs []error
	for _, p := range paths {
		if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
