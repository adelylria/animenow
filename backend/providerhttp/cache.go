package providerhttp

import (
	"container/list"
	"encoding/json"
	"time"
)

const (
	maxCacheBytes = 32 << 20
	maxCacheItems = 512
)

type cachedResponse struct {
	key     string
	body    []byte
	expires time.Time
	err     error
}

// Access is serialized by the Client mutex. Entries keep immutable bodies
// so concurrent callers can safely decode them once the lock is released.
type responseCache struct {
	entries map[string]*list.Element
	order   list.List
	bytes   int
}

func newResponseCache() responseCache {
	return responseCache{entries: make(map[string]*list.Element)}
}

func (c *responseCache) get(key string, now time.Time) (cachedResponse, bool) {
	e := c.entries[key]
	if e == nil {
		return cachedResponse{}, false
	}
	entry := e.Value.(cachedResponse)
	if !now.Before(entry.expires) {
		c.remove(e)
		return cachedResponse{}, false
	}
	c.order.MoveToFront(e)
	return entry, true
}

func (c *responseCache) put(key string, body []byte, err error, expires time.Time) {
	if e := c.entries[key]; e != nil {
		c.remove(e)
	}
	if len(body) > maxCacheBytes {
		return
	}
	c.entries[key] = c.order.PushFront(cachedResponse{key: key, body: body, expires: expires, err: err})
	c.bytes += len(body)
	for c.bytes > maxCacheBytes || len(c.entries) > maxCacheItems {
		c.remove(c.order.Back())
	}
}

func (c *responseCache) remove(e *list.Element) {
	entry := e.Value.(cachedResponse)
	delete(c.entries, entry.key)
	c.bytes -= len(entry.body)
	c.order.Remove(e)
}

// RememberJSON primes a detail URL with an equivalent representation returned
// in a collection. A valid cached response takes precedence.
func (s *Client) RememberJSON(address string, ttl time.Duration, data any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	if _, ok := s.cache.get(address, now); ok {
		return
	}
	body, err := json.Marshal(data)
	if err == nil {
		s.cache.put(address, body, nil, now.Add(ttl))
	}
}
