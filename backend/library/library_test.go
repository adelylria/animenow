package library

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/adelylria/animenow/backend/editions"
)

func importEdition(t *testing.T, s *Store, id, kind string) editions.Edition {
	t.Helper()
	e := editions.Edition{ID: id, Host: editions.Host{Kind: kind}}
	if err := s.Import(e); err != nil {
		t.Fatal(err)
	}
	return e
}

func TestNewLibraryAndIndependentSnapshots(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	empty := s.Snapshot()
	if empty.Version != 1 || len(empty.Editions) != 0 || empty.Selected != "" {
		t.Fatal("new library must start empty")
	}
	e := importEdition(t, s, "user-episode", "mega")
	initial := s.Snapshot()
	copy := s.Snapshot()
	copy.Editions[0].Series = "overwritten by caller"
	copy.Progress[e.ID] = Progress{Seconds: 99}
	if !reflect.DeepEqual(s.Snapshot(), initial) {
		t.Fatal("snapshot shares mutable state with store")
	}
}

func TestReimportAndResume(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	other := importEdition(t, s, "other-episode", "mega")
	e, err := editions.Manual("Black Clover", "18", "es",
		"https://mega.nz/file/TEST0001#AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Import(e); err != nil {
		t.Fatal(err)
	}
	first := Progress{Seconds: 905.75, Duration: 1430, Updated: 100}
	second := Progress{Seconds: 561.25, Duration: 1428, Updated: 101}
	if err := s.SavePosition(e.ID, first); err != nil {
		t.Fatal(err)
	}
	if err := s.SavePosition(other.ID, second); err != nil {
		t.Fatal(err)
	}
	if err := s.SavePosition(e.ID, Progress{Seconds: 10, Duration: 1430, Updated: 90}); err != nil {
		t.Fatal(err)
	}
	// A repeated import updates metadata and retains progress under the stable ID.
	e.Series = "Black Clover (TV)"
	if err := s.Import(e); err != nil {
		t.Fatal(err)
	}
	s, err = Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	got := s.Snapshot()
	if got.Selected != e.ID || len(got.Editions) != 2 || got.Editions[1] != e ||
		got.Progress[e.ID] != first || got.Progress[other.ID] != second {
		t.Fatal("reimport or restart lost edition, selection or independent progress")
	}
}

func TestInvalidWritesPreserveLibrary(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	frame := importEdition(t, s, "frame", "iframe")
	before := s.Snapshot()
	position := Progress{Seconds: 10, Duration: 30, Updated: 100}
	for _, id := range []string{"unknown", frame.ID} {
		if !errors.Is(s.SavePosition(id, position), ErrEdition) {
			t.Fatal("accepted progress for unknown or iframe edition")
		}
	}
	if !errors.Is(s.Select("unknown"), ErrEdition) || !errors.Is(s.SavePosition(frame.ID, Progress{}), ErrProgress) {
		t.Fatal("invalid selection or position accepted")
	}
	if !reflect.DeepEqual(s.Snapshot(), before) {
		t.Fatal("invalid writes changed state")
	}
}

func TestFailedReplacementRollsBackAndRemovesTemporaryFile(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	first := importEdition(t, s, "first", "mega")
	importEdition(t, s, "second", "mega")
	before := s.Snapshot()
	// Renaming a file over a directory fails on Windows and macOS, even for an
	// administrator. The write and Sync still take place before the rename.
	s.path = filepath.Join(dir, "occupied")
	if err := os.Mkdir(s.path, 0700); err != nil {
		t.Fatal(err)
	}
	if err := s.Select(first.ID); err == nil {
		t.Fatal("failed replacement reported as successful")
	}
	after, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(s.Snapshot(), before) || !reflect.DeepEqual(after.Snapshot(), before) {
		t.Fatal("failed replacement changed published state or previous file")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 || entries[0].Name() != "biblioteca.json" || entries[1].Name() != "occupied" {
		t.Fatalf("unexpected library directory contents: %v", entries)
	}
}

func TestOpenPreservesUnreadableOrNewerData(t *testing.T) {
	for _, data := range []string{"{truncated", `{"version":2,"editions":[]}`} {
		dir := t.TempDir()
		path := filepath.Join(dir, "biblioteca.json")
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := Open(dir); err == nil {
			t.Fatal("accepted corrupted or unsupported library")
		}
		actual, err := os.ReadFile(path)
		if err != nil || string(actual) != data {
			t.Fatal("failed open overwrote user data")
		}
	}
	dir := t.TempDir()
	previous := State{Version: 1, Editions: []editions.Edition{{ID: "saved-episode", Host: editions.Host{Kind: "mega"}}}}
	data, err := json.Marshal(previous)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "biblioteca.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	store, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SavePosition(previous.Editions[0].ID, Progress{Seconds: 1, Duration: 2, Updated: 1}); err != nil {
		t.Fatal("failed to initialize a previous library's missing progress", err)
	}
}
