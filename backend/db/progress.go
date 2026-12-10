package db

import (
	"context"
	"database/sql"
	"errors"
)

// Progress is the last playback position saved for an episode.
type Progress struct {
	Seconds   float64
	Duration  float64
	UpdatedAt int64 // Unix milliseconds, like every time in the database.
}

// Progress returns the saved position, if any.
func (s *Service) Progress(ctx context.Context, series, episode string) (Progress, bool, error) {
	var p Progress
	err := s.db.QueryRowContext(ctx, "SELECT seconds, duration, updated_at FROM episode_progress WHERE series = ? AND episode = ?",
		series, episode).Scan(&p.Seconds, &p.Duration, &p.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Progress{}, false, nil
	}
	return p, err == nil, err
}

func (t *Tx) SaveProgress(ctx context.Context, series, episode string, p Progress) error {
	_, err := t.tx.ExecContext(ctx, `INSERT INTO episode_progress(series, episode, seconds, duration, updated_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(series, episode) DO UPDATE SET seconds = excluded.seconds, duration = excluded.duration, updated_at = excluded.updated_at`,
		series, episode, p.Seconds, p.Duration, p.UpdatedAt)
	return err
}

func (t *Tx) ClearProgress(ctx context.Context, series, episode string) error {
	_, err := t.tx.ExecContext(ctx, "DELETE FROM episode_progress WHERE series = ? AND episode = ?", series, episode)
	return err
}
