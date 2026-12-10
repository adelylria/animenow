package library

import (
	"errors"
	"math"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/adelylria/animenow/backend/db"
)

func testLibrary(t *testing.T) (*Service, func(time.Duration)) {
	t.Helper()
	database, err := db.Open(filepath.Join(t.TempDir(), "library.sqlite3"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })
	clock := time.UnixMilli(1_000_000)
	service := New(database)
	service.now = func() time.Time { return clock }
	return service, func(d time.Duration) { clock = clock.Add(d) }
}

func series(publisher string) Series {
	return Series{Series: publisher, Anime: "7442", Slug: "shingeki-no-kyojin", Title: "  Shingeki   no Kyojin ", Cover: "https://media.kitsu.app/anime/7442.jpg"}
}

func entriesByID(t *testing.T, s *Service) map[string]Entry {
	t.Helper()
	entries, err := s.Entries(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	result := make(map[string]Entry, len(entries))
	for _, entry := range entries {
		result[entry.Series.Series] = entry
	}
	return result
}

func TestKeyKeepsThePublisherNamespaces(t *testing.T) {
	for publisher, want := range map[string]string{"42": "jk:42", "3cat:75816": "3cat:75816"} {
		if key, ok := Key(publisher); !ok || key != want || publisherID(key) != publisher {
			t.Errorf("Key(%q) = %q, %v", publisher, key, ok)
		}
	}
	for _, publisher := range []string{"", "0", "042", "jk:42", "3cat:075816", "3cat:", "abc"} {
		if _, ok := Key(publisher); ok {
			t.Errorf("Key(%q) accepted", publisher)
		}
	}
}

func TestSeriesRejectsWhatTheLibraryCannotShow(t *testing.T) {
	valid := series("42")
	record, err := valid.record()
	if err != nil || record.Title != "Shingeki no Kyojin" || record.Key != "jk:42" {
		t.Fatalf("record = %+v (%v)", record, err)
	}
	for name, change := range map[string]func(*Series){
		"publisher":   func(s *Series) { s.Series = "jk:42" },
		"anime":       func(s *Series) { s.Anime = "anime" },
		"empty title": func(s *Series) { s.Title = " \t " },
		"long title":  func(s *Series) { s.Title = strings.Repeat("a", maxTitle+1) },
		"slug":        func(s *Series) { s.Slug = "Not a slug" },
		"http cover":  func(s *Series) { s.Cover = "http://media.kitsu.app/a.jpg" },
		"long cover":  func(s *Series) { s.Cover = "https://media.kitsu.app/" + strings.Repeat("a", maxCover) },
		"user cover":  func(s *Series) { s.Cover = "https://user@media.kitsu.app/a.jpg" },
	} {
		candidate := valid
		change(&candidate)
		if _, err := candidate.record(); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("%s: error = %v", name, err)
		}
	}
	for _, accepted := range []Series{
		{Series: "3cat:75816", Anime: "3cat:75816", Title: "Valentina"},
		{Series: "42", Anime: "jk:one-piece", Slug: "one-piece", Title: "One Piece"},
	} {
		if _, err := accepted.record(); err != nil {
			t.Errorf("record(%+v) = %v", accepted, err)
		}
	}
}

func TestWatchingAnEpisodeMovesTheSeriesToContinueAndClearsItsPosition(t *testing.T) {
	s, advance := testLibrary(t)
	ctx := t.Context()
	if err := s.SavePosition(ctx, series("42"), "3", Position{Seconds: 300, Duration: 1400}); err != nil {
		t.Fatal(err)
	}
	entry := entriesByID(t, s)["42"]
	if !entry.Continue || entry.Resume == nil || entry.Resume.Episode != "3" || entry.Resume.Seconds != 300 || entry.Watched != "" {
		t.Fatalf("after a position = %+v", entry)
	}
	advance(time.Second)
	if err := s.SetWatched(ctx, series("42"), "3", true); err != nil {
		t.Fatal(err)
	}
	if position, err := s.Position(ctx, "42", "3"); err != nil || position != (Position{}) {
		t.Fatalf("position after watching = %+v (%v)", position, err)
	}
	entry = entriesByID(t, s)["42"]
	if !entry.Continue || entry.Resume != nil || entry.Watched != "3" || entry.Updated != 1_001_000 || entry.Title != "Shingeki no Kyojin" {
		t.Fatalf("after watching = %+v", entry)
	}
	state, err := s.Watched(ctx, "42", []string{"2", "3"})
	if err != nil || !state.Saved || !slices.Equal(state.Watched, []string{"3"}) {
		t.Fatalf("watched = %+v (%v)", state, err)
	}
	if err := s.SetWatched(ctx, series("42"), "3", false); err != nil {
		t.Fatal(err)
	}
	if entries := entriesByID(t, s); len(entries) != 0 {
		t.Fatalf("a series without activity stays listed: %+v", entries)
	}
}

func TestPositionsNearTheStartAreForgotten(t *testing.T) {
	s, advance := testLibrary(t)
	ctx := t.Context()
	if err := s.SavePosition(ctx, series("42"), "5", Position{Seconds: 600, Duration: 1400}); err != nil {
		t.Fatal(err)
	}
	if position, err := s.Position(ctx, "42", "5"); err != nil || position != (Position{Seconds: 600, Duration: 1400}) {
		t.Fatalf("saved position = %+v (%v)", position, err)
	}
	advance(time.Second)
	if err := s.SavePosition(ctx, series("42"), "5", Position{Seconds: 4, Duration: 1400}); err != nil {
		t.Fatal(err)
	}
	if position, err := s.Position(ctx, "42", "5"); err != nil || position != (Position{}) {
		t.Fatalf("position after starting over = %+v (%v)", position, err)
	}
	for _, invalid := range []Position{
		{Seconds: -1, Duration: 10}, {Seconds: 11, Duration: 10}, {Seconds: 1, Duration: 0},
		{Seconds: math.NaN(), Duration: 10}, {Seconds: 1, Duration: math.Inf(1)}, {Seconds: 1, Duration: maxDuration + 1},
	} {
		if err := s.SavePosition(ctx, series("42"), "5", invalid); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("SavePosition(%+v) = %v", invalid, err)
		}
	}
	if err := s.SavePosition(ctx, series("42"), "05", Position{Seconds: 20, Duration: 30}); !errors.Is(err, ErrInvalidInput) {
		t.Errorf("SavePosition with an invalid episode = %v", err)
	}
}

func TestAnOlderPositionDoesNotHideNewerMarks(t *testing.T) {
	s, advance := testLibrary(t)
	ctx := t.Context()
	if err := s.SavePosition(ctx, series("42"), "2", Position{Seconds: 100, Duration: 1400}); err != nil {
		t.Fatal(err)
	}
	advance(time.Minute)
	if err := s.SetWatched(ctx, series("42"), "7", true); err != nil {
		t.Fatal(err)
	}
	if entry := entriesByID(t, s)["42"]; entry.Resume != nil || entry.Watched != "7" {
		t.Fatalf("entry = %+v", entry)
	}
}

func TestFollowingAndDismissingAreIndependent(t *testing.T) {
	s, advance := testLibrary(t)
	ctx := t.Context()
	if err := s.Follow(ctx, series("3cat:75816"), true); err != nil {
		t.Fatal(err)
	}
	followed := entriesByID(t, s)["3cat:75816"]
	if !followed.Following || followed.Continue || followed.Updated != 1_000_000 {
		t.Fatalf("followed series = %+v", followed)
	}
	if err := s.SetWatched(ctx, series("42"), "1", true); err != nil {
		t.Fatal(err)
	}
	advance(time.Second)
	if err := s.Dismiss(ctx, "42"); err != nil {
		t.Fatal(err)
	}
	if entries := entriesByID(t, s); len(entries) != 1 || entries["3cat:75816"].Series.Series == "" {
		t.Fatalf("after dismissing = %+v", entries)
	}
	advance(time.Second)
	if err := s.SetWatched(ctx, series("42"), "2", true); err != nil {
		t.Fatal(err)
	}
	if entry := entriesByID(t, s)["42"]; !entry.Continue || entry.Watched != "2" {
		t.Fatalf("a new episode brings it back: %+v", entry)
	}
	if err := s.Follow(ctx, series("3cat:75816"), false); err != nil {
		t.Fatal(err)
	}
	if _, listed := entriesByID(t, s)["3cat:75816"]; listed {
		t.Fatal("an unfollowed series without activity is still listed")
	}
	if err := s.Dismiss(ctx, "99"); !errors.Is(err, ErrNotFound) {
		t.Errorf("dismissing an unsaved series = %v", err)
	}
	if err := s.Dismiss(ctx, "jk:42"); !errors.Is(err, ErrInvalidInput) {
		t.Errorf("dismissing an invalid series = %v", err)
	}
}

func TestSaveRegistersEarlierMarks(t *testing.T) {
	s, _ := testLibrary(t)
	ctx := t.Context()
	state, err := s.Watched(ctx, "42", []string{"1"})
	if err != nil || state.Saved || len(state.Watched) != 0 {
		t.Fatalf("before saving = %+v (%v)", state, err)
	}
	if err := s.Save(ctx, series("42")); err != nil {
		t.Fatal(err)
	}
	if state, err = s.Watched(ctx, "42", []string{"1"}); err != nil || !state.Saved {
		t.Fatalf("after saving = %+v (%v)", state, err)
	}
	for _, invalid := range [][]string{{"01"}, slices.Repeat([]string{"1"}, MaxEpisodes+1)} {
		if _, err := s.Watched(ctx, "42", invalid); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("Watched(%d episodes) = %v", len(invalid), err)
		}
	}
	if err := s.SetWatched(ctx, series("42"), "1.0001", true); !errors.Is(err, ErrInvalidInput) {
		t.Errorf("SetWatched with an invalid episode = %v", err)
	}
	if _, err := s.Position(ctx, "042", "1"); !errors.Is(err, ErrInvalidInput) {
		t.Errorf("Position with an invalid series = %v", err)
	}
}

func TestWithoutADatabaseEveryRequestIsUnavailable(t *testing.T) {
	s := New(nil)
	ctx := t.Context()
	checks := map[string]error{
		"save":     s.Save(ctx, series("42")),
		"watched":  s.SetWatched(ctx, series("42"), "1", true),
		"position": s.SavePosition(ctx, series("42"), "1", Position{Seconds: 20, Duration: 30}),
		"follow":   s.Follow(ctx, series("42"), true),
		"dismiss":  s.Dismiss(ctx, "42"),
	}
	_, checks["read watched"] = s.Watched(ctx, "42", []string{"1"})
	_, checks["read position"] = s.Position(ctx, "42", "1")
	_, checks["entries"] = s.Entries(ctx)
	for name, err := range checks {
		if !errors.Is(err, ErrUnavailable) {
			t.Errorf("%s = %v", name, err)
		}
	}
}
