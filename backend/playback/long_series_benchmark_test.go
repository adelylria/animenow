package playback

import (
	"context"
	"strconv"
	"testing"
	"testing/synctest"
	"time"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/editions"
	"github.com/adelylria/animenow/backend/providerhttp"
)

const (
	longSeriesEpisodes = 120
	longSeriesPageSize = 24
	longSeriesCallTime = 3 * time.Millisecond
)

func longSeriesPages() map[string]editions.ListPage {
	pages := make(map[string]editions.ListPage)
	cursor := ""
	for start := 1; start <= longSeriesEpisodes; start += longSeriesPageSize {
		var page editions.ListPage
		end := min(start+longSeriesPageSize-1, longSeriesEpisodes)
		for i := start; i <= end; i++ {
			number := strconv.Itoa(i)
			page.Editions = append(page.Editions, testEdition(number, number))
		}
		if end < longSeriesEpisodes {
			page.Next = strconv.Itoa(end + 1)
		}
		pages[cursor] = page
		cursor = page.Next
	}
	return pages
}

type seriesMeasurement struct {
	passes, calls int
	elapsed       time.Duration
}

// Use a fresh service per series so the benchmark always starts cold.
func measureLongSeries(tb testing.TB, pages map[string]editions.ListPage) seriesMeasurement {
	tb.Helper()
	var result seriesMeasurement
	providerCall := func() {
		result.calls++
		time.Sleep(longSeriesCallTime)
	}
	source := provider{
		id: "fansubscat",
		list: func(_ context.Context, _ *providerhttp.Client, _ catalog.Anime, cursor string) (editions.ListPage, error) {
			providerCall()
			page, ok := pages[cursor]
			if !ok {
				tb.Fatalf("unexpected page cursor %q", cursor)
			}
			return page, nil
		},
		resolve: func(_ context.Context, _ *providerhttp.Client, _ catalog.Anime, number, id string) (editions.Edition, error) {
			providerCall()
			return testEdition(number, id), nil
		},
	}
	service := testAvailability(source)
	start := time.Now()
	for range longSeriesEpisodes {
		result.passes++
		report, err := service.AutoAvailability(tb.Context(), "12")
		if err != nil {
			tb.Fatal(err)
		}
		if report.Status == "complete" {
			if report.Count != longSeriesEpisodes {
				tb.Fatalf("complete count = %d, want %d", report.Count, longSeriesEpisodes)
			}
			result.elapsed = time.Since(start)
			return result
		}
		if report.RetryAfterMs <= 0 {
			tb.Fatalf("missing delay after pass %d", result.passes)
		}
		time.Sleep(time.Duration(report.RetryAfterMs) * time.Millisecond)
	}
	tb.Fatal("series never completed")
	return result
}

func TestLongSeriesAvailabilityPacing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		pages := longSeriesPages()
		result := measureLongSeries(t, pages)
		calls := longSeriesEpisodes + len(pages)
		if result.passes != 10 || result.calls != calls {
			t.Fatalf("got %d passes and %d provider calls, want 10 and %d", result.passes, result.calls, calls)
		}
		wantTime := time.Duration(calls)*longSeriesCallTime + time.Duration(result.passes-1)*passInterval
		if result.elapsed != wantTime {
			t.Fatalf("virtual time = %v, want %v", result.elapsed, wantTime)
		}
		t.Logf("%d passes, %d provider calls, %.3f simulated seconds per series", result.passes, result.calls, result.elapsed.Seconds())
	})
}

func BenchmarkLongSeriesAvailability(b *testing.B) {
	pages := longSeriesPages()
	var calls, passes int
	for b.Loop() {
		result := measureLongSeries(b, pages)
		calls += result.calls
		passes += result.passes
	}
	b.ReportMetric(float64(passes)/float64(b.N), "passes/series")
	b.ReportMetric(float64(calls)/float64(b.N), "provider_calls/series")
}
