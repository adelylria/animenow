package db_test

import (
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

func TestOpenRejectsNewerSchemaWithoutChangingVersion(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.sqlite")
	conn, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	if _, err := conn.ExecContext(t.Context(), "PRAGMA user_version = 2"); err != nil {
		t.Fatal(err)
	}
	store, err := db.Open(path)
	if err == nil {
		_ = store.Close()
		t.Fatal("opened an unsupported schema version")
	}
	var version int
	if err := conn.QueryRowContext(t.Context(), "PRAGMA user_version").Scan(&version); err != nil || version != 2 {
		t.Fatalf("after opening, schema version = %d (%v)", version, err)
	}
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

func mark(t *testing.T, store *db.Service, series, episode string, watched bool) {
	t.Helper()
	if err := store.SetWatched(t.Context(), series, episode, watched); err != nil {
		t.Fatal(err)
	}
}

func checkWatched(t *testing.T, store *db.Service, series string, episodes []string, want ...string) {
	t.Helper()
	got, err := store.Watched(t.Context(), series, episodes)
	if err != nil || got == nil || !slices.Equal(got, want) {
		t.Fatalf("watched episodes for %s = %v (%v), want %v", series, got, err, want)
	}
}
