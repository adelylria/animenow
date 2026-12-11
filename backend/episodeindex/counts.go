package episodeindex

import (
	"os"
	"path/filepath"
	"time"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/jsonfile"
)

const (
	// Airing series publish an episode every week or so. The others seldom
	// change, and a series the publisher lacks is rarely added later.
	airingFreshness  = time.Hour
	settledFreshness = 24 * time.Hour
	// An older total still fills a card in while a newer one is read.
	countRetention  = 30 * 24 * time.Hour
	rememberedLimit = 1024
	maxCountsFile   = 256 << 10
	maxCount        = 100000
)

// remembered is a total the publisher's index confirmed when it was checked.
type remembered struct {
	Count   int       `json:"count"`
	Checked time.Time `json:"checked"`
}

// freshFor is how long the total of a series with this Kitsu status holds.
func freshFor(status string) time.Duration {
	if status == "current" {
		return airingFreshness
	}
	return settledFreshness
}

func (r remembered) count(status string, now time.Time) Count {
	return Count{Count: r.Count, Status: Complete, Stale: now.Sub(r.Checked) >= freshFor(status)}
}

func (s *Service) remember(id string, total int) {
	s.counts.Put(id, remembered{Count: total, Checked: time.Now()}, countRetention)
}

// Remembered returns the totals already known for the entries of a listing,
// without asking the publisher. A stale total is still shown until a newer
// one replaces it.
func (s *Service) Remembered(entries []catalog.Anime) map[string]Count {
	now := time.Now()
	counts := make(map[string]Count)
	for _, anime := range entries {
		if known, ok := s.counts.Get(anime.ID); ok {
			counts[anime.ID] = known.count(anime.Status, now)
		}
	}
	return counts
}

// RestoreCounts reads the totals SaveCounts kept, before the server accepts
// requests. A missing, old or damaged file is the same as a first start.
func (s *Service) RestoreCounts(path string) {
	var rows map[string]remembered
	if jsonfile.Read(path, maxCountsFile, &rows) != nil {
		return
	}
	now := time.Now()
	for id, row := range rows {
		expires := row.Checked.Add(countRetention)
		if catalog.ValidID(id) && row.Count >= 0 && row.Count <= maxCount && !row.Checked.After(now) && now.Before(expires) {
			s.counts.PutUntil(id, row, expires)
		}
	}
}

// SaveCounts keeps the totals for the next session. It runs at shutdown, so
// no request waits for the disk.
func (s *Service) SaveCounts(path string) error {
	rows := make(map[string]remembered)
	s.counts.Each(func(id string, row remembered, _ time.Time) { rows[id] = row })
	if len(rows) == 0 {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	return jsonfile.Replace(path, rows)
}
