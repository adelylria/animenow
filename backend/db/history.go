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

// SetWatched commits the requested state before returning.
func (s *Service) SetWatched(ctx context.Context, series, episode string, watched bool) error {
	query := "DELETE FROM watched_episodes WHERE series = ? AND episode = ?"
	if watched {
		query = "INSERT INTO watched_episodes(series, episode) VALUES (?, ?) ON CONFLICT(series, episode) DO NOTHING"
	}
	_, err := s.db.ExecContext(ctx, query, series, episode)
	return err
}
