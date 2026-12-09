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

func expectAuto(t *testing.T, s *Service, count int, status AvailabilityStatus, retry time.Duration) {
	t.Helper()
	got, err := s.AutoAvailability(t.Context(), "12")
	want := AutoAvailability{Availability: Availability{Count: count, Status: status}, RetryAfterMs: retry.Milliseconds()}
	if err != nil || got != want {
		t.Fatalf("got %+v (%v), want %+v", got, err, want)
	}
}

func TestAutoAvailabilityProgressEvenWithoutNewEpisodes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var pages int
		list := func(_ context.Context, cursor string) (Page, error) {
			pages++
			switch cursor {
			case "":
				return Page{Next: "2"}, nil
			case "2":
				return Page{Next: "3"}, nil
			default:
				return Page{Candidates: []Candidate{{Episode: "1.50", EditionID: "ok"}}}, nil
			}
		}
		service := testScanner(Source{List: list, Verify: alwaysVerified})
		expectAuto(t, service, 0, "unknown", passInterval)
		time.Sleep(200 * time.Millisecond)
		expectAuto(t, service, 0, "unknown", passInterval-200*time.Millisecond)
		if pages != 1 {
			t.Fatalf("early poll fetched %d pages", pages)
		}
		time.Sleep(passInterval - 200*time.Millisecond)
		expectAuto(t, service, 0, "unknown", passInterval)
		time.Sleep(passInterval)
		expectAuto(t, service, 1, "complete", 0)
		expectAuto(t, service, 1, "complete", 0)
		if pages != 3 {
			t.Errorf("got %d listings for three pages", pages)
		}
	})
}

func TestAutoAvailabilityBacksOffFailedSourceIndependently(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var failures, pages int
		offline := Source{List: func(context.Context, string) (Page, error) {
			failures++
			return Page{}, catalog.ErrUnavailable
		}}
		healthy := Source{Verify: alwaysVerified, List: func(context.Context, string) (Page, error) {
			pages++
			if pages == 1 {
				return Page{Next: "2"}, nil
			}
			return Page{Candidates: []Candidate{{Episode: "3", EditionID: "b3"}}}, nil
		}}
		service := testScanner(offline, healthy)
		expectAuto(t, service, 0, "unknown", passInterval)
		time.Sleep(passInterval)
		expectAuto(t, service, 1, "partial", initialRetry-passInterval)
		if pages != 2 || failures != 1 {
			t.Fatalf("unexpected calls: healthy=%d offline=%d", pages, failures)
		}
		time.Sleep(initialRetry - passInterval)
		for _, delay := range []time.Duration{30 * time.Second, time.Minute, maxRetry, maxRetry} {
			expectAuto(t, service, 1, "partial", delay)
			expectAuto(t, service, 1, "partial", delay)
			time.Sleep(delay)
		}
		if failures != 5 {
			t.Errorf("failed source called %d times, want five attempts", failures)
		}
	})
}

func TestAutoAvailabilityLongScanAndCacheExpiry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var firstPages int
		list := func(_ context.Context, cursor string) (Page, error) {
			if cursor == "" {
				firstPages++
				cursor = "1"
			}
			n, _ := strconv.Atoi(cursor)
			page := Page{Candidates: []Candidate{{Episode: cursor, EditionID: cursor}}}
			if n < 5 {
				page.Next = strconv.Itoa(n + 1)
			}
			return page, nil
		}
		service := testScanner(Source{List: list, Verify: alwaysVerified})
		for n := 1; n < 5; n++ {
			expectAuto(t, service, n, "partial", passInterval)
			time.Sleep(5 * time.Minute)
		}
		expectAuto(t, service, 5, "complete", 0)
		time.Sleep(completeAvailabilityTTL - time.Second)
		expectAuto(t, service, 5, "complete", 0)
		if firstPages != 1 {
			t.Fatalf("active count restarted %d times", firstPages-1)
		}
		time.Sleep(time.Second)
		expectAuto(t, service, 1, "partial", passInterval)
	})
}

func TestAutoAvailabilityCycleIsInconclusiveUntilSourceRecovers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		list := func(_ context.Context, cursor string) (Page, error) {
			if cursor == "a" {
				return Page{Next: "b"}, nil
			}
			return Page{Next: "a"}, nil
		}
		service := testScanner(Source{List: list})
		expectAuto(t, service, 0, "unknown", passInterval)
		time.Sleep(passInterval)
		expectAuto(t, service, 0, "unknown", passInterval)
		time.Sleep(passInterval)
		expectAuto(t, service, 0, "unknown", initialRetry)
	})
}

func TestAutoAvailabilityActiveScansSurviveFullCache(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		service := New(cachePressureSources)
		for i := range 128 {
			expectAutoStatus(t, service, strconv.Itoa(100+i), AvailabilityComplete)
		}
		for _, want := range []AvailabilityStatus{AvailabilityUnknown, AvailabilityComplete} {
			for _, id := range []string{"12", "13"} {
				expectAutoStatus(t, service, id, want)
			}
			time.Sleep(passInterval)
		}
	})
}

func cachePressureSources(id string) []Source {
	return []Source{{
		List: func(_ context.Context, cursor string) (Page, error) {
			if id != "12" && id != "13" {
				return Page{}, nil
			}
			if cursor == "" {
				return Page{Next: "last"}, nil
			}
			return Page{Candidates: []Candidate{{Episode: "1", EditionID: "ready"}}}, nil
		},
		Verify: alwaysVerified,
	}}
}

func expectAutoStatus(t *testing.T, service *Service, id string, want AvailabilityStatus) {
	t.Helper()
	got, err := service.AutoAvailability(t.Context(), id)
	if err != nil || got.Status != want {
		t.Fatalf("scan %s: got %+v (%v), want %s", id, got, err, want)
	}
}

func TestAutoAvailabilityWaiterResumesCancelledOwnersWork(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		attempts := 0
		service := testScanner(Source{List: func(ctx context.Context, _ string) (Page, error) {
			attempts++
			if attempts == 1 {
				<-ctx.Done()
				return Page{}, ctx.Err()
			}
			return Page{}, nil
		}})
		ctx, cancel := context.WithCancel(t.Context())
		owner := make(chan error, 1)
		go func() {
			_, err := service.AutoAvailability(ctx, "12")
			owner <- err
		}()
		synctest.Wait()
		waiter := make(chan AutoAvailability, 1)
		go func() {
			report, _ := service.AutoAvailability(t.Context(), "12")
			waiter <- report
		}()
		synctest.Wait()
		cancel()
		if err := <-owner; !errors.Is(err, context.Canceled) {
			t.Errorf("owner returned %v", err)
		}
		if report := <-waiter; attempts != 2 || report.Status != "complete" {
			t.Errorf("waiter got %+v after %d attempts", report, attempts)
		}
	})
}

func TestAutoAvailabilityWaiterCanCancelSharedPass(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		pages := 0
		service := testScanner(Source{List: func(context.Context, string) (Page, error) {
			pages++
			time.Sleep(time.Second)
			return Page{}, nil
		}})
		first := make(chan AutoAvailability)
		go func() {
			result, _ := service.AutoAvailability(t.Context(), "12")
			first <- result
		}()
		synctest.Wait()
		ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
		defer cancel()
		if _, err := service.AutoAvailability(ctx, "12"); !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("cancelled caller returned %v", err)
		}
		if result := <-first; pages != 1 || result.Status != "complete" {
			t.Errorf("other caller got %+v after %d pages", result, pages)
		}
		time.Sleep(emptyAvailabilityTTL)
		expectAuto(t, service, 0, "complete", 0)
		if pages != 2 {
			t.Error("zero count was not rechecked after expiry")
		}
	})
}
