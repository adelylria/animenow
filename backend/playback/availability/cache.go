package availability

import (
	"sync"
	"time"

	"github.com/adelylria/animenow/backend/cache"
)

const (
	completeAvailabilityTTL = time.Hour
	emptyAvailabilityTTL    = 5 * time.Minute
)

type availabilityMode int

const (
	initialAvailability availabilityMode = iota
	manualAvailability
	automaticAvailability
)

type availabilityEntry struct {
	scan           *availabilityScan
	summary        Availability
	publishedTotal int
	recheck        time.Time
	nextAuto       time.Time
}

func (e availabilityEntry) report() AutoAvailability {
	result := AutoAvailability{Availability: e.summary}
	if e.summary.Status != AvailabilityComplete {
		result.RetryAfterMs = max(1, (time.Until(e.nextAuto) + time.Millisecond - 1).Milliseconds())
		if e.publishedTotal > 0 {
			total := e.publishedTotal
			result.PublishedTotal = &total
		}
	}
	return result
}

func (e availabilityEntry) fresh(mode availabilityMode) bool {
	if e.summary.Status == AvailabilityComplete {
		return true
	}
	switch mode {
	case automaticAvailability:
		return time.Now().Before(e.nextAuto)
	case initialAvailability:
		return time.Now().Before(e.recheck)
	default:
		return false
	}
}

type availabilityFlight struct {
	done  chan struct{}
	entry availabilityEntry
	err   error
}

type availabilityCache struct {
	mu      sync.Mutex
	entries cache.Cache[availabilityEntry]
	active  map[string]*availabilityFlight
	slots   chan struct{}
}

func newAvailabilityCache() availabilityCache {
	return availabilityCache{
		active: make(map[string]*availabilityFlight),
		slots:  make(chan struct{}, 2),
	}
}

func (s *Service) beginAvailability(id string, mode availabilityMode) (availabilityEntry, *availabilityFlight) {
	c := &s.availability
	c.mu.Lock()
	defer c.mu.Unlock()
	if flight := c.active[id]; flight != nil {
		return availabilityEntry{}, flight
	}
	entry, found := c.entries.Get(id)
	if found && entry.fresh(mode) {
		return entry, nil
	}
	flight := &availabilityFlight{done: make(chan struct{})}
	c.active[id] = flight
	if !found {
		entry.scan = newAvailabilityScan(s.sources(id))
	}
	return entry, flight
}

func (c *availabilityCache) finish(id string, flight *availabilityFlight, entry availabilityEntry, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	retention := time.Until(entry.scan.expires)
	if entry.summary.Status == AvailabilityComplete {
		entry.scan = nil
		retention = completeAvailabilityTTL
		if entry.summary.Count == 0 {
			retention = emptyAvailabilityTTL
		}
	}
	if err != nil {
		entry.recheck = time.Time{}
		entry.nextAuto = time.Time{}
	}
	flight.entry, flight.err = entry, err
	c.entries.Put(id, entry, retention)
	delete(c.active, id)
	close(flight.done)
}
