package availability

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"

	"github.com/adelylria/animenow/backend/catalog"
)

func TestCompletedCountsSurviveRestartUntilOriginalExpiry(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cache", "counts.json")
	synctest.Test(t, func(t *testing.T) {
		calls := 0
		sources := func(id string) []Source {
			return []Source{{
				List: func(context.Context, string) (Page, error) {
					calls++
					if id == "12" {
						return Page{Candidates: []Candidate{{Episode: "1", EditionID: "copy"}}}, nil
					}
					return Page{}, nil
				},
				Verify: func(context.Context, string, string) (bool, error) {
					return true, nil
				},
			}}
		}
		first := New(sources)
		assertStoredCount(t, first, "12", 1)
		assertStoredCount(t, first, "42", 0)
		if err := first.SaveAvailability(path); err != nil {
			t.Fatal(err)
		}
		time.Sleep(4 * time.Minute)
		second := New(sources)
		second.RestoreAvailability(path)
		assertStoredCount(t, second, "12", 1)
		assertStoredCount(t, second, "42", 0)
		if calls != 2 {
			t.Fatalf("reopened fresh counts made extra calls: %d", calls)
		}
		time.Sleep(time.Minute)
		assertStoredCount(t, second, "42", 0)
		assertStoredCount(t, second, "12", 1)
		if calls != 3 {
			t.Fatalf("only the expired zero should be rechecked: %d calls", calls)
		}
	})
}

func assertStoredCount(t *testing.T, s *Service, id string, count int) {
	t.Helper()
	got, err := s.AutoAvailability(t.Context(), id)
	if err != nil || got.Status != AvailabilityComplete || got.Count != count {
		t.Fatalf("series %s: got %+v, %v", id, got, err)
	}
}

func TestCountStoreIgnoresCorruptionAndPartialResults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "counts.json")
	if err := os.WriteFile(path, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	s := New(func(string) []Source {
		return []Source{{List: func(context.Context, string) (Page, error) {
			return Page{}, catalog.ErrUnavailable
		}}}
	})
	s.RestoreAvailability(path)
	got, err := s.AutoAvailability(t.Context(), "12")
	if err != nil || got.Status != AvailabilityUnknown {
		t.Fatalf("unavailable source produced %+v, %v", got, err)
	}
	saved := filepath.Join(filepath.Dir(path), "saved-counts.json")
	if err := s.SaveAvailability(saved); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(saved); !os.IsNotExist(err) {
		t.Fatalf("inconclusive probe should not be written to disk, got %v", err)
	}
}
