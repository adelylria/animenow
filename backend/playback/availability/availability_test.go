package availability

import (
	"context"
	"errors"
	"strconv"
	"testing"
	"testing/synctest"
	"time"

	"github.com/adelylria/animenow/backend/catalog"
)

func testScanner(sources ...Source) *Service {
	return New(func(string) []Source { return sources })
}

func alwaysVerified(context.Context, string, string) (bool, error) {
	return true, nil
}

func expectAvailability(t *testing.T, service *Service, more bool, want Availability) {
	t.Helper()
	got, err := service.Availability(t.Context(), "12", more)
	if err != nil || got != want {
		t.Fatalf("availability = %+v, %v; want %+v", got, err, want)
	}
}

func TestAvailabilityResumesUnverifiedCopiesAfterBudget(t *testing.T) {
	episode := "1"
	rows := make([]Candidate, maxChecks+1)
	for i := range maxChecks + 1 {
		rows[i] = Candidate{Episode: episode, EditionID: strconv.Itoa(i)}
	}
	service := testScanner(Source{
		List: func(context.Context, string) (Page, error) {
			return Page{Candidates: rows}, nil
		},
		Verify: func(_ context.Context, _, id string) (bool, error) {
			return id == rows[maxChecks].EditionID, nil
		},
	})
	expectAvailability(t, service, false, Availability{Count: 0, Status: "unknown"})
	expectAvailability(t, service, true, Availability{Count: 1, Status: "complete"})
}

func TestAvailabilityKeepsVerifiedEpisodesWhenAResolutionTimesOut(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var attempts int
		service := testScanner(Source{
			List: func(context.Context, string) (Page, error) {
				return Page{Candidates: []Candidate{{Episode: "1", EditionID: "ready"}, {Episode: "2", EditionID: "later"}}}, nil
			},
			Verify: func(ctx context.Context, _, _ string) (bool, error) {
				attempts++
				if attempts == 2 {
					<-ctx.Done()
					return false, ctx.Err()
				}
				return true, nil
			},
		})
		expectAvailability(t, service, false, Availability{Count: 1, Status: "partial"})
		expectAvailability(t, service, true, Availability{Count: 2, Status: "complete"})
		if attempts != 3 {
			t.Errorf("got %d resolutions", attempts)
		}
	})
}

func TestAvailabilityCoalescesConcurrentProbes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var lists int
		service := testScanner(Source{List: func(context.Context, string) (Page, error) {
			lists++
			time.Sleep(time.Second)
			return Page{Next: "next"}, nil
		}})
		result := make(chan Availability, 2)
		for range 2 {
			go func() {
				summary, _ := service.Availability(t.Context(), "12", true)
				result <- summary
			}()
		}
		for range 2 {
			if got := <-result; got != (Availability{Count: 0, Status: "unknown"}) {
				t.Errorf("unexpected shared availability: %+v", got)
			}
		}
		if lists != 1 {
			t.Errorf("expected a single shared listing, got %d", lists)
		}
		if _, err := service.Availability(t.Context(), "bad", false); !errors.Is(err, catalog.ErrInvalidInput) {
			t.Fatal("invalid ID accepted", err)
		}
	})
}
