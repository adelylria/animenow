package playback

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/editions"
	"github.com/adelylria/animenow/backend/providerhttp"
)

func TestListEpisodeOffersAdvertisedOptionsWithoutResolvingThem(t *testing.T) {
	previewCalls, verifiedCalls := 0, 0
	row := editions.Edition{ID: "dub", Provider: "fansubscat", Episode: "629", Audio: "ca", Host: editions.Host{Kind: "iframe", URL: "https://anime.fansubs.cat/embed/123"}}
	other := row
	other.ID, other.Episode = "other", "630"
	service := New(nil, func(context.Context, string) (catalog.Anime, error) { return catalog.Anime{ID: "12"}, nil })
	service.providers = []provider{
		{id: "fansubscat", name: "Fansubs.cat",
			advertised: func(context.Context, *providerhttp.Client, catalog.Anime, string) ([]editions.Edition, error) {
				previewCalls++
				return []editions.Edition{row, row, other}, nil
			},
			lookup: func(context.Context, *providerhttp.Client, catalog.Anime, string) ([]editions.Edition, error) {
				verifiedCalls++
				return nil, nil
			},
		},
		{id: "jkanime", name: "JKAnime", lookup: func(context.Context, *providerhttp.Client, catalog.Anime, string) ([]editions.Edition, error) {
			return nil, providerhttp.ErrUnavailable
		}},
	}
	for range 2 {
		list, err := service.ListEpisode(t.Context(), "12", "629", "")
		if err != nil || !list.Partial || len(list.Editions) != 1 || list.Editions[0].ID != "dub" || list.Editions[0].Audio != "ca" {
			t.Fatalf("partial episode options %+v, %v", list, err)
		}
		raw, _ := json.Marshal(list)
		if strings.Contains(string(raw), "https://") {
			t.Fatalf("listed a player URL: %s", raw)
		}
	}
	if verifiedCalls != 0 || previewCalls != 1 {
		t.Fatalf("preview=%d verified=%d", previewCalls, verifiedCalls)
	}
	verified, err := service.Lookup(t.Context(), "12", "629")
	if err != nil || len(verified.Editions) != 0 || verifiedCalls != 1 {
		t.Fatalf("unverified listing shared a playback result: %+v, %v", verified, err)
	}
}

func TestListDoesNotOpenFilesOrOtherProviders(t *testing.T) {
	const key = "1234567890123456789012345678901234567890123"
	row := editions.Edition{ID: "edition", Provider: "first", Episode: "2.5", EpisodeTitle: "Especial", Audio: "ja", Language: "ca",
		Host: editions.Host{Kind: "mega", URL: "https://mega.nz/file/12345678#" + key}}
	pageCalls, lookupCalls := 0, 0
	service := New(nil, func(context.Context, string) (catalog.Anime, error) { return catalog.Anime{ID: "12"}, nil })
	service.providers = []provider{
		{id: "first", name: "First", list: func(_ context.Context, _ *providerhttp.Client, anime catalog.Anime, cursor string) (editions.ListPage, error) {
			pageCalls++
			if anime.ID != "12" || cursor != "first-page" {
				t.Errorf("wrong series or cursor: %s %s", anime.ID, cursor)
			}
			missingAudio := row
			missingAudio.Audio, missingAudio.ID = "und", "unknown"
			return editions.ListPage{Editions: []editions.Edition{row, row, missingAudio}, Next: "next-page"}, nil
		}, lookup: func(_ context.Context, _ *providerhttp.Client, _ catalog.Anime, n string) ([]editions.Edition, error) {
			lookupCalls++
			if n != row.Episode {
				t.Errorf("looked up episode %s", n)
			}
			return []editions.Edition{row}, nil
		}},
		{id: "other", name: "Other", lookup: func(context.Context, *providerhttp.Client, catalog.Anime, string) ([]editions.Edition, error) {
			t.Error("selected edition looked up an unrelated provider")
			return nil, nil
		}},
	}
	for range 2 {
		page, err := service.List(t.Context(), "12", "first", "first-page")
		if err != nil {
			t.Fatal(err)
		}
		checkListedPage(t, page, key)
	}
	if lookupCalls != 0 || pageCalls != 1 {
		t.Fatalf("opening and revisiting a list made %d episode lookups and %d page requests", lookupCalls, pageCalls)
	}
	selected, err := service.LookupProvider(t.Context(), "12", "2.5", "first", row.ID)
	if err != nil || len(selected.Editions) != 1 || selected.Editions[0].Host.URL != row.Host.URL || lookupCalls != 1 {
		t.Fatal("could not resolve the selected edition")
	}
	if _, err := service.List(t.Context(), "12", "nonexistent", ""); !errors.Is(err, catalog.ErrInvalidInput) {
		t.Fatal(err)
	}
	if _, err := service.List(t.Context(), "12", "first", strings.Repeat("x", 161)); !errors.Is(err, catalog.ErrInvalidInput) {
		t.Fatal(err)
	}
}

func TestLookupReusesTheVerifiedExternalListingUntilItExpires(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		calls := 0
		want := editions.Edition{ID: "3cat-11111", Provider: "3cat", Episode: "629", Audio: "ca",
			Host: editions.Host{Kind: "external", URL: "https://www.3cat.cat/3cat/programa/video/1111111/"}}
		service := testPlayback(provider{id: provider3Cat, name: "3Cat",
			lookup: func(_ context.Context, _ *providerhttp.Client, _ catalog.Anime, number string) ([]editions.Edition, error) {
				calls++
				if number != want.Episode {
					t.Errorf("queried episode %q", number)
				}
				return []editions.Edition{want}, nil
			},
		})
		page, err := service.ListEpisode(t.Context(), "12", want.Episode, "")
		if err != nil || len(page.Editions) != 1 || calls != 1 {
			t.Fatalf("lookup in list returned %+v (%v), calls %d", page, err, calls)
		}
		time.Sleep(4 * time.Minute)
		for _, expected := range []int{1, 2} {
			result, err := service.LookupProvider(t.Context(), "12", want.Episode, want.Provider, want.ID)
			if err != nil || len(result.Editions) != 1 || result.Editions[0].ID != want.ID || calls != expected {
				t.Fatalf("expected %d checks, got %+v (%v) and %d calls", expected, result, err, calls)
			}
			time.Sleep(time.Minute)
		}
	})
}

func checkListedPage(t *testing.T, page Page, key string) {
	t.Helper()
	if len(page.Editions) != 1 || page.Next != "next-page" || page.Editions[0].EpisodeTitle != "Especial" {
		t.Fatalf("unexpected page %+v", page)
	}
	data, err := json.Marshal(page)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), key) || strings.Contains(string(data), "https://") {
		t.Fatal("listed editions should not expose playback URLs")
	}
}

func TestPartialListPreservesRowsAndRetriesTheSamePage(t *testing.T) {
	first := editions.Edition{ID: "3cat-11111", Provider: "3cat", Episode: "1", Audio: "ca",
		Host: editions.Host{Kind: "external", URL: "https://www.3cat.cat/3cat/programa/video/1111111/"}}
	second := first
	second.ID, second.Episode = "3cat-22222", "2"
	service := New(nil, func(context.Context, string) (catalog.Anime, error) { return catalog.Anime{ID: "12"}, nil })
	calls := 0
	service.providers = []provider{{id: "3cat", list: func(context.Context, *providerhttp.Client, catalog.Anime, string) (editions.ListPage, error) {
		calls++
		if calls == 1 {
			return editions.ListPage{Editions: []editions.Edition{first}}, providerhttp.ErrUnavailable
		}
		return editions.ListPage{Editions: []editions.Edition{first, second}}, nil
	}}}
	hit, err := service.List(t.Context(), "12", "3cat", "")
	if err != nil || !hit.Partial || len(hit.Editions) != 1 {
		t.Fatalf("partial page %+v, error %v", hit, err)
	}
	hit, err = service.List(t.Context(), "12", "3cat", "")
	if err != nil || hit.Partial || len(hit.Editions) != 2 || calls != 2 {
		t.Fatalf("retry returned %+v, error %v", hit, err)
	}
}

func TestSelectedCopyUsesItsResolver(t *testing.T) {
	calls := 0
	service := New(nil, func(context.Context, string) (catalog.Anime, error) { return catalog.Anime{ID: "12"}, nil })
	service.providers = []provider{{id: "fansubscat", name: "Fansubs.cat",
		resolve: func(_ context.Context, _ *providerhttp.Client, _ catalog.Anime, number, id string) (editions.Edition, error) {
			calls++
			if id == "withdrawn" {
				return editions.Edition{}, catalog.ErrNotFound
			}
			return editions.Edition{ID: id, Episode: number, Audio: "ja", Language: "ca",
				Host: editions.Host{Kind: "iframe", URL: "https://anime.fansubs.cat/embed/123"}}, nil
		}}}
	for _, id := range []string{"copy-a", "copy-b", "copy-a", "withdrawn"} {
		result, err := service.LookupProvider(t.Context(), "12", "3", "fansubscat", id)
		if err != nil || len(result.Unavailable) != 0 {
			t.Fatalf("unexpected error resolving %s: %v, %v", id, err, result.Unavailable)
		}
		if id == "withdrawn" {
			if len(result.Editions) != 0 {
				t.Fatal("returned a withdrawn edition")
			}
		} else if len(result.Editions) != 1 || result.Editions[0].ID != id {
			t.Fatalf("wrong edition returned for %s", id)
		}
	}
	if calls != 3 {
		t.Errorf("selected copies needed %d resolutions, want 3", calls)
	}
}
