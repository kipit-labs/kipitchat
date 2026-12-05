package klipy

import (
	"fmt"
	"runtime"
	"strings"
	"testing"
)

// The cache keeps the max GIFs used last: a get makes one the most recent, and past max the least recent goes.
func TestCacheEvictsTheLeastRecentlyUsed(t *testing.T) {
	c := newCache(3)
	for _, s := range []string{"a", "b", "c"} {
		c.put(known{slug: s})
	}
	if _, ok := c.get("a"); !ok { // a is now the most recent; b the least
		t.Fatal("a missing")
	}
	c.put(known{slug: "d"})
	if _, ok := c.get("b"); ok {
		t.Error("b, the least recently used, still kept")
	}
	for _, s := range []string{"a", "c", "d"} {
		if _, ok := c.get(s); !ok {
			t.Errorf("%s dropped", s)
		}
	}
	c.put(known{slug: "c", urls: [4]string{"x"}}) // again: replaced, not added
	if k, _ := c.get("c"); k.urls[0] != "x" || c.len() != 3 {
		t.Errorf("c = %+v, %d kept", k, c.len())
	}
}

// Full, the cache holds MaxKnown GIFs and stays under 1 MB of heap with KLIPY-sized URLs.
func TestCacheMemory(t *testing.T) {
	url := func(i, f int) string {
		return fmt.Sprintf("https://static.klipy.com/ii/%032x/%02x/%02x/%s.webp", i, i%256, f, strings.Repeat("x", 8))
	}
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	c := newCache(MaxKnown)
	for i := range 3 * MaxKnown {
		k := known{slug: fmt.Sprintf("some-gif-slug-%d", i)}
		for f := range k.urls {
			k.urls[f] = url(i, f)
		}
		c.put(k)
	}
	runtime.GC()
	runtime.ReadMemStats(&after)
	if c.len() != MaxKnown {
		t.Errorf("%d kept, want %d", c.len(), MaxKnown)
	}
	heap := int64(after.HeapAlloc) - int64(before.HeapAlloc)
	t.Logf("%d GIFs: %d KB of heap, %d bytes each", MaxKnown, heap/1024, heap/MaxKnown)
	if heap > 1<<20 {
		t.Errorf("%d KB of heap for a full cache, over 1 MB", heap/1024)
	}
	runtime.KeepAlive(c)
}
