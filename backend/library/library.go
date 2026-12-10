// Package library keeps the series the user watches or follows, their watched
// episodes and the playback positions to resume.
package library

import (
	"context"
	"errors"
	"math"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/db"
	"github.com/adelylria/animenow/backend/editions"
)

var (
	ErrInvalidInput = errors.New("invalid library request")
	// ErrUnavailable reports that the local database could not be opened.
	ErrUnavailable = errors.New("library unavailable")
	ErrNotFound    = errors.New("series not in the library")
)

const (
	MaxEpisodes = 100
	maxTitle    = 300
	maxCover    = 1024
	// A position this close to the start is not worth resuming.
	minResume   = 10
	maxDuration = 24 * 60 * 60
)

type Service struct {
	db  *db.Service
	now func() time.Time
}

// New uses the local database. Without one, every request is unavailable.
func New(database *db.Service) *Service {
	return &Service{db: database, now: time.Now}
}

// Key maps the publisher ID reported by the episode index to the key stored
// with its watched marks.
func Key(publisher string) (string, bool) {
	if catalog.ValidID(publisher) {
		return "jk:" + publisher, true
	}
	_, official := catalog.ThreeCatProgram(publisher)
	return publisher, official
}

func publisherID(key string) string {
	return strings.TrimPrefix(key, "jk:")
}

// Series identifies a publisher's series and how the library shows it.
type Series struct {
	Series string `json:"series"` // Publisher ID from the episode index.
	Anime  string `json:"anime"`  // Catalog entry that opens it.
	Slug   string `json:"slug"`   // Publisher slug used by its schedule, if known.
	Title  string `json:"title"`
	Cover  string `json:"cover"`
}

func (s Series) record() (db.Series, error) {
	key, ok := Key(s.Series)
	title := strings.Join(strings.Fields(s.Title), " ")
	if !ok || !catalog.ValidAnimeID(s.Anime) || title == "" || utf8.RuneCountInString(title) > maxTitle ||
		(s.Slug != "" && !catalog.ValidJKAnimeSlug(s.Slug)) || !validCover(s.Cover) {
		return db.Series{}, ErrInvalidInput
	}
	return db.Series{Key: key, Anime: s.Anime, Slug: s.Slug, Title: title, Cover: s.Cover}, nil
}

func validCover(address string) bool {
	if address == "" {
		return true
	}
	u, err := url.Parse(address)
	return len(address) <= maxCover && err == nil && u.Scheme == "https" && u.Host != "" && u.User == nil
}

// Position is where playback stopped in an episode.
type Position struct {
	Seconds  float64 `json:"seconds"`
	Duration float64 `json:"duration"`
}

func (p Position) valid() bool {
	finite := !math.IsNaN(p.Seconds) && !math.IsNaN(p.Duration) && !math.IsInf(p.Duration, 0)
	return finite && p.Seconds >= 0 && p.Duration > 0 && p.Seconds <= p.Duration && p.Duration <= maxDuration
}

func (s *Service) store() (*db.Service, error) {
	if s.db == nil {
		return nil, ErrUnavailable
	}
	return s.db, nil
}

// update saves the series and applies its change in the same transaction.
func (s *Service) update(ctx context.Context, series Series, change func(*db.Tx, string, int64) error) error {
	store, err := s.store()
	if err != nil {
		return err
	}
	record, err := series.record()
	if err != nil {
		return err
	}
	now := s.now().UnixMilli()
	return store.Update(ctx, func(tx *db.Tx) error {
		if err := tx.SaveSeries(ctx, record); err != nil {
			return err
		}
		return change(tx, record.Key, now)
	})
}

// WatchedEpisodes reports the marks among some episodes and whether the
// series is already saved, so marks made before the library can join it.
type WatchedEpisodes struct {
	Watched []string `json:"watched"`
	Saved   bool     `json:"saved"`
}

func (s *Service) Watched(ctx context.Context, publisher string, episodes []string) (WatchedEpisodes, error) {
	key, ok := Key(publisher)
	if !ok || len(episodes) > MaxEpisodes || slices.ContainsFunc(episodes, func(number string) bool {
		return !editions.ValidEpisode(number)
	}) {
		return WatchedEpisodes{}, ErrInvalidInput
	}
	store, err := s.store()
	if err != nil {
		return WatchedEpisodes{}, err
	}
	watched, err := store.Watched(ctx, key, episodes)
	if err != nil {
		return WatchedEpisodes{}, err
	}
	saved, err := store.Saved(ctx, key)
	return WatchedEpisodes{Watched: watched, Saved: saved}, err
}

// Save adds the series to the library, or refreshes how it is shown.
func (s *Service) Save(ctx context.Context, series Series) error {
	return s.update(ctx, series, func(*db.Tx, string, int64) error { return nil })
}

// SetWatched marks an episode, which also discards its saved position.
func (s *Service) SetWatched(ctx context.Context, series Series, episode string, watched bool) error {
	if !editions.ValidEpisode(episode) {
		return ErrInvalidInput
	}
	return s.update(ctx, series, func(tx *db.Tx, key string, now int64) error {
		if err := tx.SetWatched(ctx, key, episode, watched, now); err != nil || !watched {
			return err
		}
		return tx.ClearProgress(ctx, key, episode)
	})
}

// Position returns where to resume an episode, or a zero position.
func (s *Service) Position(ctx context.Context, publisher, episode string) (Position, error) {
	key, ok := Key(publisher)
	if !ok || !editions.ValidEpisode(episode) {
		return Position{}, ErrInvalidInput
	}
	store, err := s.store()
	if err != nil {
		return Position{}, err
	}
	saved, _, err := store.Progress(ctx, key, episode)
	return Position{Seconds: saved.Seconds, Duration: saved.Duration}, err
}

// SavePosition remembers where playback stopped. A position near the start
// clears the saved one, so starting over is remembered too.
func (s *Service) SavePosition(ctx context.Context, series Series, episode string, p Position) error {
	if !editions.ValidEpisode(episode) || !p.valid() {
		return ErrInvalidInput
	}
	return s.update(ctx, series, func(tx *db.Tx, key string, now int64) error {
		if p.Seconds < minResume {
			return tx.ClearProgress(ctx, key, episode)
		}
		return tx.SaveProgress(ctx, key, episode, db.Progress{Seconds: p.Seconds, Duration: p.Duration, UpdatedAt: now})
	})
}

// Follow adds the series to the user's list, or removes it.
func (s *Service) Follow(ctx context.Context, series Series, following bool) error {
	return s.update(ctx, series, func(tx *db.Tx, key string, now int64) error {
		if !following {
			now = 0
		}
		return tx.SetFollowed(ctx, key, now)
	})
}

// Dismiss hides a series from "continue watching" until it is watched again.
func (s *Service) Dismiss(ctx context.Context, publisher string) error {
	key, ok := Key(publisher)
	if !ok {
		return ErrInvalidInput
	}
	store, err := s.store()
	if err != nil {
		return err
	}
	now := s.now().UnixMilli()
	return store.Update(ctx, func(tx *db.Tx) error {
		found, err := tx.Dismiss(ctx, key, now)
		if err == nil && !found {
			err = ErrNotFound
		}
		return err
	})
}

// Entry is a series the user is watching or following.
type Entry struct {
	Series
	Following bool `json:"following"`
	// Continue places the series among the episodes in progress.
	Continue bool    `json:"continue"`
	Watched  string  `json:"watched,omitempty"` // Highest watched episode.
	Resume   *Resume `json:"resume,omitempty"`
	Updated  int64   `json:"updated"` // Latest activity, in Unix milliseconds.
}

// Resume is an episode left unfinished after the latest watched mark.
type Resume struct {
	Episode string `json:"episode"`
	Position
}

// Entries lists the series in progress or followed, most recent activity first.
func (s *Service) Entries(ctx context.Context) ([]Entry, error) {
	store, err := s.store()
	if err != nil {
		return nil, err
	}
	saved, err := store.Library(ctx)
	if err != nil {
		return nil, err
	}
	entries := make([]Entry, 0, len(saved))
	for _, e := range saved {
		activity := max(e.WatchedAt, e.Position.UpdatedAt)
		entry := Entry{
			Series:    Series{Series: publisherID(e.Key), Anime: e.Anime, Slug: e.Slug, Title: e.Title, Cover: e.Cover},
			Following: e.FollowedAt > 0, Continue: activity > e.DismissedAt,
			Watched: e.Watched, Updated: max(activity, e.FollowedAt),
		}
		if e.Resume != "" && e.Position.UpdatedAt >= e.WatchedAt {
			entry.Resume = &Resume{Episode: e.Resume, Position: Position{Seconds: e.Position.Seconds, Duration: e.Position.Duration}}
		}
		if entry.Following || entry.Continue {
			entries = append(entries, entry)
		}
	}
	return entries, nil
}
