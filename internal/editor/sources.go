package editor

import (
	"context"
	"image"
	"sync"

	"sheetsmith/internal/formats"
	"sheetsmith/internal/imgutil"
)

// ProxyEdge is the long-edge size of the in-memory working copy of each
// source. It is plenty for previews and for most print cells; exports
// reload the original from disk only when a sticker is enlarged beyond it.
const ProxyEdge = 2400

// Source status values reported to the UI.
const (
	StatusLoading = "loading"
	StatusReady   = "ready"
	StatusError   = "error"
)

type source struct {
	done  chan struct{}
	proxy *image.NRGBA
	fullW int
	fullH int
	err   error
	// warning is a non-fatal decode message, e.g. unsupported SVG features.
	warning string
}

func (s *source) isProxy() bool {
	return s.proxy != nil && (s.proxy.Rect.Dx() < s.fullW || s.proxy.Rect.Dy() < s.fullH)
}

// sourceCache loads each file once, concurrently, and shares the result.
type sourceCache struct {
	mu       sync.Mutex
	items    map[string]*source
	sem      chan struct{} // limits parallel decodes (memory)
	onChange func()
}

func newSourceCache(onChange func()) *sourceCache {
	// The empty path is "no image" (text stickers): always ready, no pixels.
	none := &source{done: make(chan struct{})}
	close(none.done)
	return &sourceCache{items: map[string]*source{"": none}, sem: make(chan struct{}, 4), onChange: onChange}
}

// get returns the source, starting a load if needed. It does not block.
func (c *sourceCache) get(path string) *source {
	c.mu.Lock()
	defer c.mu.Unlock()
	if s, ok := c.items[path]; ok {
		return s
	}
	s := &source{done: make(chan struct{})}
	c.items[path] = s
	go c.load(path, s)
	return s
}

func (c *sourceCache) load(path string, s *source) {
	c.sem <- struct{}{}
	defer func() { <-c.sem }()
	img, err := formats.Load(context.Background(), path, formats.DefaultOptions)
	if w, ok := formats.AsWarning(err); ok && img != nil {
		s.warning, err = w.Message, nil
	}
	if err != nil {
		s.err = err
	} else {
		full := imgutil.ToNRGBA(img)
		s.fullW, s.fullH = full.Rect.Dx(), full.Rect.Dy()
		s.proxy = imgutil.Fit(full, ProxyEdge)
	}
	close(s.done)
	if c.onChange != nil {
		c.onChange()
	}
}

// wait blocks until the source is loaded or ctx ends.
func (c *sourceCache) wait(ctx context.Context, path string) (*source, error) {
	s := c.get(path)
	select {
	case <-s.done:
		return s, s.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// status reports a source's load state without starting a load:
// status, error message, warning message.
func (c *sourceCache) status(path string) (status, errMsg, warning string) {
	c.mu.Lock()
	s, ok := c.items[path]
	c.mu.Unlock()
	if !ok {
		return StatusLoading, "", ""
	}
	select {
	case <-s.done:
		if s.err != nil {
			return StatusError, s.err.Error(), ""
		}
		return StatusReady, "", s.warning
	default:
		return StatusLoading, "", ""
	}
}

// size returns a loaded source's full pixel size without blocking.
func (c *sourceCache) size(path string) (w, h int, ok bool) {
	c.mu.Lock()
	s, found := c.items[path]
	c.mu.Unlock()
	if !found {
		return 0, 0, false
	}
	select {
	case <-s.done:
		return s.fullW, s.fullH, s.err == nil
	default:
		return 0, 0, false
	}
}

// forget drops a source so it reloads (e.g. the file changed on disk).
func (c *sourceCache) forget(path string) {
	c.mu.Lock()
	delete(c.items, path)
	c.mu.Unlock()
}
