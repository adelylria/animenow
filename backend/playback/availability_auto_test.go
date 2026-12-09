package playback

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/editions"
	"github.com/adelylria/animenow/backend/playback/availability"
	"github.com/adelylria/animenow/backend/providerhttp"
)

func expectAuto(t *testing.T, s *availability.Service, count int, status availability.AvailabilityStatus, retry time.Duration) {
	t.Helper()
	got, err := s.AutoAvailability(t.Context(), "12")
	want := availability.AutoAvailability{Availability: availability.Availability{Count: count, Status: status}, RetryAfterMs: retry.Milliseconds()}
	if err != nil || got != want {
		t.Fatalf("got %+v (%v), want %+v", got, err, want)
	}
}

func workingEdition(_ context.Context, _ *providerhttp.Client, _ catalog.Anime, n, id string) (editions.Edition, error) {
	return testEdition(n, id), nil
}

func TestAutoAvailabilityOnlyChecksJKAnimeUntilMatched(t *testing.T) {
	for _, tt := range []struct {
		name   string
		err    error
		status availability.AvailabilityStatus
		retry  time.Duration
	}{
		{"missing series", nil, availability.AvailabilityComplete, 0},
		{"provider unavailable", catalog.ErrUnavailable, availability.AvailabilityUnknown, initialRetry},
	} {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				secondary := provider{id: providerFansubs, list: func(context.Context, *providerhttp.Client, catalog.Anime, string) (editions.ListPage, error) {
					t.Error("secondary provider checked before a JKAnime match")
					return editions.ListPage{}, nil
				}}
				primary := provider{id: providerJKAnime, list: func(context.Context, *providerhttp.Client, catalog.Anime, string) (editions.ListPage, error) {
					return editions.ListPage{SeriesMissing: true}, tt.err
				}}
				service := testAvailability(secondary, primary)
				expectAuto(t, service, 0, tt.status, tt.retry)
				expectAuto(t, service, 0, tt.status, tt.retry)
			})
		})
	}
}

func TestAutoAvailabilityCountsOtherProviderAfterFirstJKAnimePass(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		available := func(id providerID, episode string) provider {
			return provider{id: id, resolve: workingEdition, list: func(context.Context, *providerhttp.Client, catalog.Anime, string) (editions.ListPage, error) {
				return editions.ListPage{Editions: []editions.Edition{testEdition(episode, episode)}}, nil
			}}
		}
		service := testAvailability(available(providerJKAnime, "1"), available(providerFansubs, "2"))
		expectAuto(t, service, 1, availability.AvailabilityPartial, passInterval)
		time.Sleep(passInterval)
		expectAuto(t, service, 2, availability.AvailabilityComplete, 0)
	})
}

func TestAutoAvailabilityPartialPageWithWithdrawnCopyBacksOff(t *testing.T) {
	t.Run("whole page", func(t *testing.T) { testPartialPageBackoff(t, false) })
	t.Run("per chapter", func(t *testing.T) { testPartialPageBackoff(t, true) })
}

func testPartialPageBackoff(t *testing.T, overlap bool) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		var pages, resolutions int
		list := func(context.Context, *providerhttp.Client, catalog.Anime, string) (editions.ListPage, error) {
			pages++
			page := editions.ListPage{Editions: []editions.Edition{testEdition("1", "removed")}}
			return page, catalog.ErrUnavailable
		}
		resolve := func(context.Context, *providerhttp.Client, catalog.Anime, string, string) (editions.Edition, error) {
			resolutions++
			return editions.Edition{}, catalog.ErrNotFound
		}
		source := provider{id: "a", list: list, resolve: resolve}
		if overlap {
			source.listChapters = func(ctx context.Context, client *providerhttp.Client, anime catalog.Anime, cursor string, onChapter func([]editions.Edition)) (editions.ListPage, error) {
				page, err := list(ctx, client, anime, cursor)
				onChapter(page.Editions)
				return page, err
			}
		}
		service := testAvailability(source)
		expectAuto(t, service, 0, "unknown", passInterval)
		time.Sleep(passInterval)
		expectAuto(t, service, 0, "unknown", initialRetry)
		time.Sleep(initialRetry)
		expectAuto(t, service, 0, "unknown", 2*initialRetry)
		if resolutions != 1 || pages != 3 {
			t.Errorf("got %d resolutions and %d page requests", resolutions, pages)
		}
	})
}
