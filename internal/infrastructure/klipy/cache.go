package klipy

import (
	"container/list"
	"sync"
	"time"

	"github.com/kipit-labs/kipitchat/internal/domain"
)

// gifFiles are the GIF files Media serves, in this order in a known GIF's urls.
var gifFiles = [...]string{domain.GIFSmall, domain.GIFSmallStill, domain.GIFMedium, domain.GIFMediumStill}

// fileIndex is file's place in gifFiles, -1 for none.
func fileIndex(file string) int {
	for i, f := range gifFiles {
		if f == file {
			return i
		}
	}
	return -1
}

// known is what is kept of a GIF: the URLs of the files Media serves, and nothing else ("" for one it hasn't). For a
// slug KLIPY hasn't, missing is until when it isn't asked about again.
type known struct {
	slug    string
	urls    [len(gifFiles)]string
	missing time.Time
}

// cache holds the last max GIFs seen, the least recently used going first.
type cache struct {
	mu     sync.Mutex
	max    int
	order  *list.List // of *known, the most recently used first
	bySlug map[string]*list.Element
}

func newCache(maxGIFs int) *cache {
	return &cache{max: maxGIFs, order: list.New(), bySlug: map[string]*list.Element{}}
}

// get is the GIF slug names, if kept, which becomes the most recently used.
func (c *cache) get(slug string) (known, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.bySlug[slug]
	if !ok {
		return known{}, false
	}
	c.order.MoveToFront(e)
	return *e.Value.(*known), true
}

// put keeps k as the most recently used, dropping the least recently used past max.
func (c *cache) put(k known) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if e, ok := c.bySlug[k.slug]; ok {
		*e.Value.(*known) = k
		c.order.MoveToFront(e)
		return
	}
	c.bySlug[k.slug] = c.order.PushFront(&k)
	if c.order.Len() > c.max {
		last := c.order.Back()
		c.order.Remove(last)
		delete(c.bySlug, last.Value.(*known).slug)
	}
}

func (c *cache) len() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.order.Len()
}
