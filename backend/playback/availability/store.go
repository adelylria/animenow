package availability

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/jsonfile"
)

type storedCount struct {
	Count   int       `json:"count"`
	Expires time.Time `json:"expires"`
}

// RestoreAvailability reads completed counts before the server starts accepting requests.
// A missing, old or corrupt cache is equivalent to a cold start.
func (s *Service) RestoreAvailability(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	const maxSize = 128 << 10
	data, err := io.ReadAll(io.LimitReader(f, maxSize+1))
	if err != nil || len(data) > maxSize {
		return
	}
	var rows map[string]storedCount
	if json.Unmarshal(data, &rows) != nil {
		return
	}
	now := time.Now()
	for id, row := range rows {
		if !catalog.ValidAnimeID(id) || !row.valid(now) {
			continue
		}
		entry := availabilityEntry{summary: Availability{Count: row.Count, Status: AvailabilityComplete}}
		s.availability.entries.PutUntil(id, entry, row.Expires)
	}
}

func (r storedCount) valid(now time.Time) bool {
	lifetime := completeAvailabilityTTL
	if r.Count == 0 {
		lifetime = emptyAvailabilityTTL
	}
	ttl := r.Expires.Sub(now)
	return r.Count >= 0 && ttl > 0 && ttl <= lifetime
}

func (s *Service) completedCounts() map[string]storedCount {
	rows := make(map[string]storedCount)
	s.availability.entries.Each(func(id string, entry availabilityEntry, expires time.Time) {
		if entry.summary.Status == AvailabilityComplete {
			rows[id] = storedCount{entry.summary.Count, expires}
		}
	})
	return rows
}

// SaveAvailability writes a bounded snapshot at shutdown. Card requests never wait for disk I/O.
func (s *Service) SaveAvailability(path string) error {
	rows := s.completedCounts()
	if len(rows) == 0 {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	return jsonfile.Replace(path, rows)
}
