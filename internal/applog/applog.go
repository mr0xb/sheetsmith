// Package applog collects the backend's log messages for the in-app debug
// console. It keeps the most recent entries in memory (so the console can
// show what happened before it was opened), forwards each new entry to a
// sink (the app streams them to the UI as events), and echoes everything to
// stderr so `wails dev` and terminal runs still show the log.
package applog

import (
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"
)

// Levels, lowest to highest.
const (
	Debug = "debug"
	Info  = "info"
	Warn  = "warn"
	Error = "error"
)

// Entry is one log message.
type Entry struct {
	Seq    uint64    `json:"seq"` // increasing; lets the UI merge the backlog with live events
	Time   time.Time `json:"time"`
	Level  string    `json:"level"`
	Source string    `json:"source"` // "go" for app code, "wails" for the framework
	Msg    string    `json:"msg"`
}

// Log is a fixed-size, concurrency-safe ring of entries.
type Log struct {
	mu   sync.Mutex
	buf  []Entry
	next int // write position once buf is full
	seq  uint64
	sink func(Entry)
	echo io.Writer
}

// New returns a log that keeps the last capacity entries.
func New(capacity int) *Log {
	return &Log{buf: make([]Entry, 0, capacity), echo: os.Stderr}
}

// Default is the app-wide log. Package code logs with the helpers below.
var Default = New(1000)

// SetSink sets the function called (outside the lock) for every new entry.
func (l *Log) SetSink(f func(Entry)) {
	l.mu.Lock()
	l.sink = f
	l.mu.Unlock()
}

// SetEcho sets where entries are also written as text (nil to disable).
func (l *Log) SetEcho(w io.Writer) {
	l.mu.Lock()
	l.echo = w
	l.mu.Unlock()
}

// Add records a message. Multi-line messages stay one entry.
func (l *Log) Add(level, source, msg string) Entry {
	msg = strings.TrimRight(msg, "\n")
	l.mu.Lock()
	l.seq++
	e := Entry{Seq: l.seq, Time: time.Now(), Level: level, Source: source, Msg: msg}
	if len(l.buf) < cap(l.buf) {
		l.buf = append(l.buf, e)
	} else {
		l.buf[l.next] = e
		l.next = (l.next + 1) % len(l.buf)
	}
	sink, echo := l.sink, l.echo
	l.mu.Unlock()

	if echo != nil {
		fmt.Fprintf(echo, "%s %-5s [%s] %s\n", e.Time.Format("15:04:05.000"), strings.ToUpper(level), source, msg)
	}
	if sink != nil {
		sink(e)
	}
	return e
}

// Entries returns the buffered entries, oldest first.
func (l *Log) Entries() []Entry {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make([]Entry, 0, len(l.buf))
	out = append(out, l.buf[l.next:]...)
	return append(out, l.buf[:l.next]...)
}

// Writer returns an io.Writer that records each line written to it, for
// log.SetOutput. Lines from the standard log package carry no level, so
// they are recorded at the given level.
func (l *Log) Writer(level, source string) io.Writer {
	return writerFunc(func(p []byte) (int, error) {
		for _, line := range strings.Split(strings.TrimRight(string(p), "\n"), "\n") {
			if line != "" {
				l.Add(level, source, line)
			}
		}
		return len(p), nil
	})
}

type writerFunc func([]byte) (int, error)

func (f writerFunc) Write(p []byte) (int, error) { return f(p) }

// Debugf, Infof, Warnf and Errorf log app messages to Default.
func Debugf(format string, args ...any) { Default.Add(Debug, "go", fmt.Sprintf(format, args...)) }
func Infof(format string, args ...any)  { Default.Add(Info, "go", fmt.Sprintf(format, args...)) }
func Warnf(format string, args ...any)  { Default.Add(Warn, "go", fmt.Sprintf(format, args...)) }
func Errorf(format string, args ...any) { Default.Add(Error, "go", fmt.Sprintf(format, args...)) }
