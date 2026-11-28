package editor

import (
	"context"
	"image"
	"sync"

	"sheetsmith/internal/formats"
	"sheetsmith/internal/imgutil"
)

type imageNRGBA = image.NRGBA

// fullCache decodes original files at full resolution during an export.
// Images used by more than one sticker are kept until the export ends;
// single-use images are released right after rendering.
type fullCache struct {
	mu    sync.Mutex
	uses  map[string]int
	items map[string]*image.NRGBA
}

func newFullCache(uses map[string]int) *fullCache {
	return &fullCache{uses: uses, items: map[string]*image.NRGBA{}}
}

func (c *fullCache) get(ctx context.Context, path string) (*image.NRGBA, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if img, ok := c.items[path]; ok {
		return img, nil
	}
	raw, err := formats.Load(ctx, path, formats.DefaultOptions)
	if _, ok := formats.AsWarning(err); ok && raw != nil {
		err = nil // already reported when the source was first loaded
	}
	if err != nil {
		return nil, err
	}
	img := imgutil.ToNRGBA(raw)
	if c.uses[path] > 1 {
		c.items[path] = img
	}
	return img, nil
}
