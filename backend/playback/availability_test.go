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

const (
	passInterval = 250 * time.Millisecond
	initialRetry = 15 * time.Second
)

func testAvailability(providers ...provider) *availability.Service {
	return testPlayback(providers...).AvailabilityScanner()
}

func testPlayback(providers ...provider) *Service {
	service := New(nil, func(_ context.Context, id string) (catalog.Anime, error) {
		return catalog.Anime{ID: id}, nil
	})
	service.providers = providers
	return service
}

func testEdition(number, id string) editions.Edition {
	return editions.Edition{ID: id, Episode: number, Audio: "ja", Language: "ca",
		Host: editions.Host{Kind: "iframe", URL: "https://anime.fansubs.cat/embed/12"}}
}

func expectAvailability(t *testing.T, service *availability.Service, more bool, want availability.Availability) {
	t.Helper()
	got, err := service.Availability(t.Context(), "12", more)
	if err != nil || got != want {
		t.Fatalf("availability = %+v, %v; want %+v", got, err, want)
	}
}

func TestAvailabilityResumesPagesAndCountsOnlyResolvedEpisodes(t *testing.T) {
	var pages, resolutions int
	first := provider{id: "first", list: func(_ context.Context, _ *providerhttp.Client, _ catalog.Anime, cursor string) (editions.ListPage, error) {
		pages++
		if cursor == "" {
			return editions.ListPage{Next: "more", Editions: []editions.Edition{
				testEdition("1.50", "withdrawn"), testEdition("1.50", "working"), testEdition("2", "wrong-episode"),
			}}, nil
		}
		return editions.ListPage{Editions: []editions.Edition{testEdition("3", "next-page")}}, nil
	}, resolve: func(_ context.Context, _ *providerhttp.Client, _ catalog.Anime, n, id string) (editions.Edition, error) {
		resolutions++
		switch id {
		case "withdrawn":
			return editions.Edition{}, catalog.ErrNotFound
		case "wrong-episode":
			return testEdition("22", id), nil
		default:
			return testEdition(n, id), nil
		}
	}}
	second := provider{id: "second", list: func(context.Context, *providerhttp.Client, catalog.Anime, string) (editions.ListPage, error) {
		pages++
		return editions.ListPage{Editions: []editions.Edition{testEdition("1.5", "other-audio")}}, nil
	}}
	service := testAvailability(first, second)
	expectAvailability(t, service, false, availability.Availability{Count: 1, Status: "partial"})
	expectAvailability(t, service, false, availability.Availability{Count: 1, Status: "partial"})
	expectAvailability(t, service, true, availability.Availability{Count: 2, Status: "complete"})
	expectAvailability(t, service, true, availability.Availability{Count: 2, Status: "complete"})
	if pages != 3 || resolutions != 4 {
		t.Errorf("unexpected traffic: %d listings and %d resolutions", pages, resolutions)
	}
}

func TestAvailabilityDistinguishesAbsenceFromAnUnreachableSource(t *testing.T) {
	for _, tt := range []struct {
		name    string
		failure error
		status  availability.AvailabilityStatus
	}{{"absent", catalog.ErrNotFound, "complete"}, {"service error", catalog.ErrUnavailable, "unknown"}} {
		t.Run(tt.name, func(t *testing.T) {
			service := testAvailability(provider{id: "a", list: func(context.Context, *providerhttp.Client, catalog.Anime, string) (editions.ListPage, error) {
				return editions.ListPage{}, tt.failure
			}})
			expectAvailability(t, service, false, availability.Availability{Count: 0, Status: tt.status})
		})
	}
}

func TestUnavailableCopyAllowsLaterPagesAndOldConfirmationsExpire(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		withdrawn := false
		list := func(_ context.Context, _ *providerhttp.Client, _ catalog.Anime, cursor string) (editions.ListPage, error) {
			if withdrawn {
				return editions.ListPage{}, nil
			}
			if cursor == "" {
				return editions.ListPage{Editions: []editions.Edition{testEdition("1", "offline")}, Next: "next"}, nil
			}
			return editions.ListPage{Editions: []editions.Edition{testEdition("2", "working")}}, nil
		}
		resolve := func(_ context.Context, _ *providerhttp.Client, _ catalog.Anime, n, id string) (editions.Edition, error) {
			if id == "offline" {
				return editions.Edition{}, catalog.ErrUnavailable
			}
			return testEdition(n, id), nil
		}
		service := testAvailability(provider{id: "a", list: list, resolve: resolve})
		expectAvailability(t, service, false, availability.Availability{Count: 0, Status: "unknown"})
		expectAvailability(t, service, true, availability.Availability{Count: 1, Status: "partial"})
		time.Sleep(10 * time.Minute)
		expectAvailability(t, service, true, availability.Availability{Count: 1, Status: "partial"})
		withdrawn = true
		time.Sleep(5 * time.Minute)
		expectAvailability(t, service, false, availability.Availability{Count: 0, Status: "complete"})
	})
}
