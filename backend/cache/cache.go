// Package cache provides a bounded in-memory cache with per-entry expiration.
package cache

import (
	"sync"
	"time"
)

type cached[T any] struct {
	value   T
	expires time.Time
	written uint64
}

// Cache holds up to 128 results for their individual lifetimes.
// Its zero value is empty and ready for use.
type Cache[T any] struct {
	mu       sync.Mutex
	items    map[string]cached[T]
	sequence uint64
}

func (c *Cache[T]) Get(key string) (T, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	item, ok := c.items[key]
	if ok && !time.Now().Before(item.expires) {
		delete(c.items, key)
		ok = false
	}
	return item.value, ok
}

func (c *Cache[T]) Put(key string, value T, ttl time.Duration) {
	c.PutUntil(key, value, time.Now().Add(ttl))
}

func (c *Cache[T]) PutUntil(key string, value T, expires time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.items == nil {
		c.items = make(map[string]cached[T])
	}
	if _, exists := c.items[key]; !exists && len(c.items) >= 128 {
		c.evict(time.Now())
	}
	c.sequence++
	c.items[key] = cached[T]{value: value, expires: expires, written: c.sequence}
}

// Each visits live entries with the cache locked. The visitor must not call
// back into the cache.
func (c *Cache[T]) Each(visit func(key string, value T, expires time.Time)) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	for key, item := range c.items {
		if now.Before(item.expires) {
			visit(key, item.value, item.expires)
		}
	}
}

// Evict an expired entry if possible, otherwise the least recently written.
// The caller must hold c.mu.
func (c *Cache[T]) evict(now time.Time) {
	var oldestKey string
	var oldest uint64
	for key, item := range c.items {
		if !now.Before(item.expires) {
			delete(c.items, key)
			return
		}
		if oldest == 0 || item.written < oldest {
			oldestKey, oldest = key, item.written
		}
	}
	delete(c.items, oldestKey)
}
