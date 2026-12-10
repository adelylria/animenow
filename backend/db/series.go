package db

import "context"

// Series is how the library shows and opens a publisher's series.
type Series struct {
	Key   string // Publisher series, as stored with its watched marks.
	Anime string // Catalog entry that opens it.
	Slug  string // Publisher slug used by its schedule, if known.
	Title string
	Cover string
}

// SaveSeries records or refreshes a series. An empty slug keeps the known one.
func (t *Tx) SaveSeries(ctx context.Context, s Series) error {
	_, err := t.tx.ExecContext(ctx, `INSERT INTO library_series(series, anime, slug, title, cover) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(series) DO UPDATE SET anime = excluded.anime, title = excluded.title, cover = excluded.cover,
			slug = CASE WHEN excluded.slug = '' THEN library_series.slug ELSE excluded.slug END`,
		s.Key, s.Anime, s.Slug, s.Title, s.Cover)
	return err
}

// Saved reports whether the series is in the library.
func (s *Service) Saved(ctx context.Context, series string) (bool, error) {
	var count int
	err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM library_series WHERE series = ?", series).Scan(&count)
	return count > 0, err
}

// SetFollowed follows a saved series from the given time, or stops following it at zero.
func (t *Tx) SetFollowed(ctx context.Context, series string, at int64) error {
	_, err := t.tx.ExecContext(ctx, "UPDATE library_series SET followed_at = ? WHERE series = ?", at, series)
	return err
}

// Dismiss hides a saved series from the episodes in progress until there is newer activity.
func (t *Tx) Dismiss(ctx context.Context, series string, at int64) (bool, error) {
	result, err := t.tx.ExecContext(ctx, "UPDATE library_series SET dismissed_at = ? WHERE series = ?", at, series)
	if err != nil {
		return false, err
	}
	changed, err := result.RowsAffected()
	return changed > 0, err
}

// Entry summarizes a saved series and the latest activity on it.
type Entry struct {
	Series
	FollowedAt  int64
	DismissedAt int64
	Watched     string // Highest watched episode, if any.
	WatchedAt   int64  // Time of the most recent mark.
	Resume      string // Episode with the most recently saved position, if any.
	Position    Progress
}

// The highest episode is compared as a number, so "2.50" and "2.5" rank together.
const libraryQuery = `
WITH marks AS (
	SELECT series, episode,
		MAX(watched_at) OVER (PARTITION BY series) AS latest,
		ROW_NUMBER() OVER (PARTITION BY series ORDER BY CAST(episode AS REAL) DESC, episode DESC) AS rank
	FROM watched_episodes
), positions AS (
	SELECT series, episode, seconds, duration, updated_at,
		ROW_NUMBER() OVER (PARTITION BY series ORDER BY updated_at DESC, episode DESC) AS rank
	FROM episode_progress
)
SELECT s.series, s.anime, s.slug, s.title, s.cover, s.followed_at, s.dismissed_at,
	COALESCE(m.episode, ''), COALESCE(m.latest, 0),
	COALESCE(p.episode, ''), COALESCE(p.seconds, 0), COALESCE(p.duration, 0), COALESCE(p.updated_at, 0)
FROM library_series s
LEFT JOIN marks m ON m.series = s.series AND m.rank = 1
LEFT JOIN positions p ON p.series = s.series AND p.rank = 1
ORDER BY MAX(COALESCE(m.latest, 0), COALESCE(p.updated_at, 0), s.followed_at) DESC, s.series`

// Library lists the saved series, most recent activity first.
func (s *Service) Library(ctx context.Context) ([]Entry, error) {
	rows, err := s.db.QueryContext(ctx, libraryQuery)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	entries := make([]Entry, 0)
	for rows.Next() {
		var e Entry
		if err := rows.Scan(&e.Key, &e.Anime, &e.Slug, &e.Title, &e.Cover, &e.FollowedAt, &e.DismissedAt,
			&e.Watched, &e.WatchedAt, &e.Resume, &e.Position.Seconds, &e.Position.Duration, &e.Position.UpdatedAt); err != nil {
			return nil, err
		}
		entries = append(entries, e)
	}
	return entries, rows.Err()
}
