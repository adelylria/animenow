// Package db manages the application's local SQLite database.
package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

// migrations[n] upgrades a database from schema version n to n+1.
var migrations = [][]string{
	{`CREATE TABLE watched_episodes (
		series TEXT NOT NULL,
		episode TEXT NOT NULL,
		PRIMARY KEY (series, episode)
	) WITHOUT ROWID`},
	{
		// Times are Unix milliseconds. Marks made before this version count as
		// made during the upgrade.
		`ALTER TABLE watched_episodes ADD COLUMN watched_at INTEGER NOT NULL DEFAULT 0`,
		`UPDATE watched_episodes SET watched_at = CAST(strftime('%s', 'now') AS INTEGER) * 1000`,
		`CREATE TABLE library_series (
			series TEXT PRIMARY KEY,
			anime TEXT NOT NULL,
			slug TEXT NOT NULL DEFAULT '',
			title TEXT NOT NULL,
			cover TEXT NOT NULL DEFAULT '',
			followed_at INTEGER NOT NULL DEFAULT 0,
			dismissed_at INTEGER NOT NULL DEFAULT 0
		) WITHOUT ROWID`,
		`CREATE TABLE episode_progress (
			series TEXT NOT NULL,
			episode TEXT NOT NULL,
			seconds REAL NOT NULL,
			duration REAL NOT NULL,
			updated_at INTEGER NOT NULL,
			PRIMARY KEY (series, episode)
		) WITHOUT ROWID`,
	},
}

// schemaCheck reads every column of the current schema without changing it.
var schemaCheck = []string{
	"SELECT series, episode, watched_at FROM watched_episodes LIMIT 0",
	"SELECT series, anime, slug, title, cover, followed_at, dismissed_at FROM library_series LIMIT 0",
	"SELECT series, episode, seconds, duration, updated_at FROM episode_progress LIMIT 0",
}

type Service struct {
	db *sql.DB
}

func Open(path string) (*Service, error) {
	if path == "" {
		return nil, errors.New("missing database path")
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(absolute), 0700); err != nil {
		return nil, err
	}
	dsn := url.URL{
		Scheme: "file", OmitHost: true, Path: filepath.ToSlash(absolute),
		RawQuery: "_synchronous=FULL&_busy_timeout=1500&_txlock=immediate",
	}
	db, err := sql.Open("sqlite", dsn.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := migrate(ctx, db); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("open database: %w", err)
	}
	return &Service{db: db}, nil
}

func migrate(ctx context.Context, db *sql.DB) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var version int
	if err := tx.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if version < 0 || version > len(migrations) {
		return fmt.Errorf("unsupported database schema version %d", version)
	}
	if version == len(migrations) {
		return checkSchema(ctx, tx)
	}
	for _, step := range migrations[version:] {
		for _, statement := range step {
			if _, err := tx.ExecContext(ctx, statement); err != nil {
				return err
			}
		}
	}
	if _, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", len(migrations))); err != nil {
		return err
	}
	return tx.Commit()
}

// checkSchema confirms the expected tables without modifying an existing database.
func checkSchema(ctx context.Context, tx *sql.Tx) error {
	for _, query := range schemaCheck {
		rows, err := tx.QueryContext(ctx, query)
		if err != nil {
			return err
		}
		if err := rows.Close(); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Update applies several changes atomically.
func (s *Service) Update(ctx context.Context, change func(*Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := change(&Tx{tx: tx}); err != nil {
		return err
	}
	return tx.Commit()
}

// Tx groups the writes of a single Update.
type Tx struct {
	tx *sql.Tx
}

func (s *Service) Close() error {
	return s.db.Close()
}
