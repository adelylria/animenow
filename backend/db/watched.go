package db

import (
	"context"
	"strings"
)

// Watched returns the marked episodes among the requested numbers.
func (s *Service) Watched(ctx context.Context, series string, episodes []string) ([]string, error) {
	watched := make([]string, 0)
	if len(episodes) == 0 {
		return watched, nil
	}
	args := make([]any, 1, len(episodes)+1)
	args[0] = series
	for _, episode := range episodes {
		args = append(args, episode)
	}
	placeholders := "?" + strings.Repeat(",?", len(episodes)-1)
	rows, err := s.db.QueryContext(ctx, "SELECT episode FROM watched_episodes WHERE series = ? AND episode IN ("+placeholders+") ORDER BY episode", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var number string
		if err := rows.Scan(&number); err != nil {
			return nil, err
		}
		watched = append(watched, number)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return watched, nil
}

// SetWatched adds or removes a mark. Marking an episode again records the new time.
func (t *Tx) SetWatched(ctx context.Context, series, episode string, watched bool, at int64) error {
	if !watched {
		_, err := t.tx.ExecContext(ctx, "DELETE FROM watched_episodes WHERE series = ? AND episode = ?", series, episode)
		return err
	}
	_, err := t.tx.ExecContext(ctx, `INSERT INTO watched_episodes(series, episode, watched_at) VALUES (?, ?, ?)
		ON CONFLICT(series, episode) DO UPDATE SET watched_at = excluded.watched_at`, series, episode, at)
	return err
}
