package db_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/adelylria/animenow/backend/db"
)

func TestLibrarySummarizesEachSeriesByLatestActivity(t *testing.T) {
	store := openHistory(t, filepath.Join(t.TempDir(), "library.sqlite"))
	update(t, store, func(ctx context.Context, tx *db.Tx) error {
		for _, s := range []db.Series{
			{Key: "jk:1", Anime: "11", Slug: "first", Title: "First", Cover: "https://media.kitsu.app/1.jpg"},
			{Key: "jk:2", Anime: "jk:second", Slug: "second", Title: "Second"},
			{Key: "3cat:3", Anime: "3cat:3", Title: "Third"},
			{Key: "jk:4", Anime: "44", Title: "Saved only"},
		} {
			if err := tx.SaveSeries(ctx, s); err != nil {
				return err
			}
		}
		return errors.Join(
			tx.SetWatched(ctx, "jk:1", "9", true, 100),
			tx.SetWatched(ctx, "jk:1", "10", true, 90),
			tx.SetWatched(ctx, "jk:1", "2.50", true, 110),
			tx.SaveProgress(ctx, "jk:2", "4", db.Progress{Seconds: 61, Duration: 1400, UpdatedAt: 300}),
			tx.SaveProgress(ctx, "jk:2", "3", db.Progress{Seconds: 12, Duration: 1400, UpdatedAt: 200}),
			tx.SetFollowed(ctx, "3cat:3", 200),
		)
	})

	entries, err := store.Library(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 4 {
		t.Fatalf("library has %d entries: %+v", len(entries), entries)
	}
	second, third, first, saved := entries[0], entries[1], entries[2], entries[3]
	if second.Key != "jk:2" || second.Resume != "4" || second.Position != (db.Progress{Seconds: 61, Duration: 1400, UpdatedAt: 300}) || second.Watched != "" {
		t.Errorf("series with a saved position = %+v", second)
	}
	if third.Key != "3cat:3" || third.FollowedAt != 200 || third.Watched != "" || third.Resume != "" {
		t.Errorf("followed series = %+v", third)
	}
	if first.Key != "jk:1" || first.Watched != "10" || first.WatchedAt != 110 || first.Cover == "" || first.Slug != "first" {
		t.Errorf("series with marks = %+v", first)
	}
	if saved.Key != "jk:4" || saved.Watched != "" || saved.WatchedAt != 0 || saved.FollowedAt != 0 {
		t.Errorf("series without activity = %+v", saved)
	}
}

func TestSaveSeriesRefreshesItsSnapshotButKeepsTheKnownSlug(t *testing.T) {
	store := openHistory(t, filepath.Join(t.TempDir(), "library.sqlite"))
	update(t, store, func(ctx context.Context, tx *db.Tx) error {
		return tx.SaveSeries(ctx, db.Series{Key: "jk:1", Anime: "11", Slug: "first", Title: "First"})
	})
	update(t, store, func(ctx context.Context, tx *db.Tx) error {
		return errors.Join(
			tx.SaveSeries(ctx, db.Series{Key: "jk:1", Anime: "jk:first", Title: "First (TV)", Cover: "https://cdn.jkdesa.com/assets/images/animes/image/first.jpg"}),
			tx.SetFollowed(ctx, "jk:1", 50),
		)
	})
	entries, err := store.Library(t.Context())
	want := db.Series{Key: "jk:1", Anime: "jk:first", Slug: "first", Title: "First (TV)", Cover: "https://cdn.jkdesa.com/assets/images/animes/image/first.jpg"}
	if err != nil || len(entries) != 1 || entries[0].Series != want || entries[0].FollowedAt != 50 {
		t.Fatalf("refreshed library = %+v (%v)", entries, err)
	}
	update(t, store, func(ctx context.Context, tx *db.Tx) error { return tx.SetFollowed(ctx, "jk:1", 0) })
	if entries, err = store.Library(t.Context()); err != nil || entries[0].FollowedAt != 0 {
		t.Fatalf("after unfollowing = %+v (%v)", entries, err)
	}
}

func TestProgressAndDismissalTouchOnlyTheirSeries(t *testing.T) {
	store := openHistory(t, filepath.Join(t.TempDir(), "library.sqlite"))
	update(t, store, func(ctx context.Context, tx *db.Tx) error {
		return errors.Join(
			tx.SaveSeries(ctx, db.Series{Key: "jk:1", Anime: "11", Title: "First"}),
			tx.SaveProgress(ctx, "jk:1", "5", db.Progress{Seconds: 10, Duration: 20, UpdatedAt: 1}),
			tx.SaveProgress(ctx, "jk:1", "5", db.Progress{Seconds: 15, Duration: 20, UpdatedAt: 2}),
			tx.SaveProgress(ctx, "jk:2", "5", db.Progress{Seconds: 7, Duration: 30, UpdatedAt: 3}),
		)
	})
	position, found, err := store.Progress(t.Context(), "jk:1", "5")
	if err != nil || !found || position != (db.Progress{Seconds: 15, Duration: 20, UpdatedAt: 2}) {
		t.Fatalf("saved position = %+v, %v (%v)", position, found, err)
	}
	update(t, store, func(ctx context.Context, tx *db.Tx) error { return tx.ClearProgress(ctx, "jk:1", "5") })
	if _, found, err = store.Progress(t.Context(), "jk:1", "5"); err != nil || found {
		t.Fatalf("cleared position still found = %v (%v)", found, err)
	}
	if _, found, err = store.Progress(t.Context(), "jk:2", "5"); err != nil || !found {
		t.Fatalf("other series lost its position = %v (%v)", found, err)
	}

	var dismissed, missing bool
	update(t, store, func(ctx context.Context, tx *db.Tx) (err error) {
		if dismissed, err = tx.Dismiss(ctx, "jk:1", 9); err != nil {
			return err
		}
		missing, err = tx.Dismiss(ctx, "jk:2", 9)
		return err
	})
	entries, err := store.Library(t.Context())
	if !dismissed || missing || err != nil || len(entries) != 1 || entries[0].DismissedAt != 9 {
		t.Fatalf("dismissed = %v, unsaved = %v, library = %+v (%v)", dismissed, missing, entries, err)
	}
	for series, want := range map[string]bool{"jk:1": true, "jk:2": false} {
		if saved, err := store.Saved(t.Context(), series); err != nil || saved != want {
			t.Errorf("saved(%s) = %v (%v), want %v", series, saved, err, want)
		}
	}
}

func TestUpdateRollsBackEveryChangeWhenOneFails(t *testing.T) {
	store := openHistory(t, filepath.Join(t.TempDir(), "library.sqlite"))
	failure := errors.New("stop")
	err := store.Update(t.Context(), func(tx *db.Tx) error {
		if err := tx.SaveSeries(t.Context(), db.Series{Key: "jk:1", Anime: "11", Title: "First"}); err != nil {
			return err
		}
		if err := tx.SetWatched(t.Context(), "jk:1", "1", true, 5); err != nil {
			return err
		}
		return failure
	})
	if !errors.Is(err, failure) {
		t.Fatalf("update error = %v", err)
	}
	entries, err := store.Library(t.Context())
	if err != nil || len(entries) != 0 {
		t.Fatalf("library after a failed update = %+v (%v)", entries, err)
	}
	checkWatched(t, store, "jk:1", []string{"1"})
}
