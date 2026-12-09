package playback

import (
	"context"
	"strconv"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/editions"
	"github.com/adelylria/animenow/backend/playback/availability"
	"github.com/adelylria/animenow/backend/providerhttp"
)

const (
	windowEpisodes = 4
	stageLatency   = 3 * time.Millisecond
)

func testChapterProvider(calls *atomic.Int64, overlap bool) provider {
	call := func() {
		calls.Add(1)
		time.Sleep(stageLatency)
	}
	list := func(_ context.Context, _ *providerhttp.Client, _ catalog.Anime, _ string, onChapter func([]editions.Edition)) (editions.ListPage, error) {
		var page editions.ListPage
		for i := 1; i <= windowEpisodes; i++ {
			call()
			n := strconv.Itoa(i)
			row := testEdition(n, n)
			page.Editions = append(page.Editions, row)
			if onChapter != nil {
				onChapter([]editions.Edition{row})
			}
		}
		return page, nil
	}
	source := provider{
		id: "test",
		list: func(ctx context.Context, client *providerhttp.Client, anime catalog.Anime, cursor string) (editions.ListPage, error) {
			return list(ctx, client, anime, cursor, nil)
		},
		resolve: func(_ context.Context, _ *providerhttp.Client, _ catalog.Anime, episode, id string) (editions.Edition, error) {
			call()
			return testEdition(episode, id), nil
		},
	}
	if overlap {
		source.listChapters = list
	}
	return source
}

func checkChapterWindow(tb testing.TB, service *availability.Service, id string) {
	tb.Helper()
	got, err := service.AutoAvailability(tb.Context(), id)
	if err != nil || got.Availability != (availability.Availability{Count: windowEpisodes, Status: "complete"}) {
		tb.Fatalf("chapter window returned %+v, %v", got, err)
	}
}

func TestAutoAvailabilityOverlapsListingAndVerification(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var calls atomic.Int64
		service := testAvailability(testChapterProvider(&calls, true))
		start := time.Now()
		checkChapterWindow(t, service, "12")
		if got, want := time.Since(start), (windowEpisodes+1)*stageLatency; got != want {
			t.Errorf("elapsed %v, want %v with overlapping stages", got, want)
		}
		if got := calls.Load(); got != 2*windowEpisodes {
			t.Errorf("made %d calls, want one listing and one check per chapter", got)
		}
	})
}

func BenchmarkAvailabilityWindow(b *testing.B) {
	for _, workload := range []struct {
		name    string
		overlap bool
	}{{"Sequential", false}, {"Overlapping", true}} {
		b.Run(workload.name, func(b *testing.B) {
			var calls atomic.Int64
			service := testAvailability(testChapterProvider(&calls, workload.overlap))
			id := 0
			for b.Loop() {
				id++
				checkChapterWindow(b, service, strconv.Itoa(id))
			}
			b.ReportMetric(float64(calls.Load())/float64(b.N), "provider_calls/op")
		})
	}
}
