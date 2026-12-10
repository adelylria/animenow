package db_test

import (
	"context"
	"database/sql"
	"path/filepath"
	"slices"
	"testing"

	"github.com/adelylria/animenow/backend/db"
)

func TestWatchedMarksPersistAndStayIndependent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "animenow # 100%", "history.sqlite")
	store := openHistory(t, path)
	const first, second = "jk:42", "jk:53"
	page := []string{"1", "2.5", "2.50", "7", "2.50"}

	mark(t, store, first, "1", true)
	mark(t, store, first, "2.50", true)
	mark(t, store, first, "2.50", true)
	mark(t, store, second, "2.5", true)
	mark(t, store, second, "2.50", true)
	mark(t, store, second, "7", true)
	mark(t, store, first, "3", true)
	checkWatched(t, store, first, page, "1", "2.50")
	checkWatched(t, store, second, page, "2.5", "2.50", "7")
	checkWatched(t, store, first, nil)
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}

	store = openHistory(t, path)
	checkWatched(t, store, first, page, "1", "2.50")
	mark(t, store, first, "2.50", false)
	mark(t, store, first, "2.50", false)
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}

	store = openHistory(t, path)
	checkWatched(t, store, first, page, "1")
	checkWatched(t, store, second, page, "2.5", "2.50", "7")
}

func TestOpenUpgradesVersionOneAndKeepsItsMarks(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.sqlite")
	conn := rawDatabase(t, path)
	for _, statement := range []string{
		"CREATE TABLE watched_episodes (series TEXT NOT NULL, episode TEXT NOT NULL, PRIMARY KEY (series, episode)) WITHOUT ROWID",
		"INSERT INTO watched_episodes(series, episode) VALUES ('jk:42', '1'), ('jk:42', '2.50')",
		"PRAGMA user_version = 1",
	} {
		if _, err := conn.ExecContext(t.Context(), statement); err != nil {
			t.Fatal(err)
		}
	}
	store := openHistory(t, path)
	checkWatched(t, store, "jk:42", []string{"1", "2.5", "2.50"}, "1", "2.50")
	if version := schemaVersion(t, conn); version != 2 {
		t.Fatalf("upgraded schema version = %d, want 2", version)
	}
	var unknown int
	if err := conn.QueryRowContext(t.Context(), "SELECT COUNT(*) FROM watched_episodes WHERE watched_at <= 0").Scan(&unknown); err != nil || unknown != 0 {
		t.Fatalf("marks without a time after the upgrade = %d (%v)", unknown, err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	// A current database opens without another upgrade.
	openHistory(t, path)
}

func TestOpenRejectsNewerSchemaWithoutChangingVersion(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.sqlite")
	conn := rawDatabase(t, path)
	if _, err := conn.ExecContext(t.Context(), "PRAGMA user_version = 3"); err != nil {
		t.Fatal(err)
	}
	store, err := db.Open(path)
	if err == nil {
		_ = store.Close()
		t.Fatal("opened an unsupported schema version")
	}
	if version := schemaVersion(t, conn); version != 3 {
		t.Fatalf("after opening, schema version = %d", version)
	}
}

func TestOpenRejectsCurrentVersionWithMissingTables(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.sqlite")
	conn := rawDatabase(t, path)
	if _, err := conn.ExecContext(t.Context(), "PRAGMA user_version = 2"); err != nil {
		t.Fatal(err)
	}
	if store, err := db.Open(path); err == nil {
		_ = store.Close()
		t.Fatal("opened a database without the expected tables")
	}
}

func rawDatabase(t *testing.T, path string) *sql.DB {
	t.Helper()
	conn, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

func schemaVersion(t *testing.T, conn *sql.DB) int {
	t.Helper()
	var version int
	if err := conn.QueryRowContext(t.Context(), "PRAGMA user_version").Scan(&version); err != nil {
		t.Fatal(err)
	}
	return version
}

func openHistory(t *testing.T, path string) *db.Service {
	t.Helper()
	store, err := db.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return store
}

func update(t *testing.T, store *db.Service, change func(context.Context, *db.Tx) error) {
	t.Helper()
	ctx := t.Context()
	if err := store.Update(ctx, func(tx *db.Tx) error { return change(ctx, tx) }); err != nil {
		t.Fatal(err)
	}
}

func mark(t *testing.T, store *db.Service, series, episode string, watched bool) {
	t.Helper()
	update(t, store, func(ctx context.Context, tx *db.Tx) error {
		return tx.SetWatched(ctx, series, episode, watched, 1)
	})
}

func checkWatched(t *testing.T, store *db.Service, series string, episodes []string, want ...string) {
	t.Helper()
	got, err := store.Watched(t.Context(), series, episodes)
	if err != nil || got == nil || !slices.Equal(got, want) {
		t.Fatalf("watched episodes for %s = %v (%v), want %v", series, got, err, want)
	}
}
