package playback

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"sync/atomic"
	"testing"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/editions"
	"github.com/adelylria/animenow/backend/providerhttp"
	"github.com/adelylria/animenow/backend/providers/providertest"
	"github.com/adelylria/animenow/backend/providers/trescat"
	"github.com/adelylria/animenow/backend/providers/youtube"
)

func TestLookupKeepsVerifiedLanguagesAndEpisode(t *testing.T) {
	calls := 0
	service := New(nil, func(context.Context, string) (catalog.Anime, error) {
		calls++
		return catalog.Anime{ID: "12"}, nil
	})
	item := func(id, audio, sub, episode string) editions.Edition {
		return editions.Edition{ID: id, Episode: episode, Audio: audio, Language: sub,
			Host: editions.Host{Kind: "iframe", URL: "https://anime.fansubs.cat/embed/12"}}
	}
	service.providers = []provider{
		{id: "working", name: "working", lookup: func(context.Context, *providerhttp.Client, catalog.Anime, string) ([]editions.Edition, error) {
			return []editions.Edition{
				item("d", "ca", "", "2"), item("c", "es", "", "2"), item("b", "ja", "ca", "2"),
				item("a", "ja", "es", "2"), item("a", "ja", "es", "2"), item("x", "en", "es", "2"),
				item("y", "ja", "en", "2"), item("z", "und", "ca", "2"), item("wrong", "es", "", "20"),
			}, nil
		}},
		{id: "unavailable", name: "unavailable", lookup: func(context.Context, *providerhttp.Client, catalog.Anime, string) ([]editions.Edition, error) {
			return nil, errors.New("provider offline")
		}},
	}
	for range 2 {
		got, err := service.Lookup(t.Context(), "12", "2")
		if err != nil {
			t.Fatal(err)
		}
		var ids []string
		for _, edition := range got.Editions {
			ids = append(ids, edition.ID)
		}
		if !reflect.DeepEqual(ids, []string{"a", "b", "c", "d"}) || !reflect.DeepEqual(got.Unavailable, []string{"unavailable"}) {
			t.Fatalf("unexpected IDs %q, unavailable %q", ids, got.Unavailable)
		}
	}
	if calls != 1 {
		t.Errorf("repeated lookup made %d anime requests", calls)
	}
	if _, err := service.Lookup(t.Context(), "12", "1/2"); !errors.Is(err, catalog.ErrInvalidInput) || calls != 1 {
		t.Fatal("invalid episode reached a provider")
	}
}

func TestThreeCatChecksSharingOnlyWhenTheEditionIsSelected(t *testing.T) {
	const editionID = "3cat-123"
	const page = "https://www.3cat.cat/tv3/sx3/episodi-de-prova/video/123/"
	const embedURL = "https://www.3cat.cat/video/embed/sx3/123/"
	const listing = `{"resposta":{"status":"OK","items":{"item":[{"id":123,"capitol":1,
		"tipus_contingut":"PPD","puidioma":[{"id":"PU_CATALA","main":true}],
		"programes":{"programa":[{"id":"48836"}]}}]}}}`
	const player = `{"informacio":{"id":123,"programa_id":48836,"capitol":1,
		"tipus_contingut":"PPD","estat":{"actiu":true},"permalink":"` + page + `"},
		"idiomes":[{"id":"PU_CATALA","main":true}],
		"media":{"url":[{"active":true,"file":"https://example.invalid/fixture.mp4"}]}}`
	const share = `<div class="F-insereixCodi"><div class="F-codiEmbed">
		<input id="codiEmbed" class="embed" value="&lt;iframe src=&quot;` + embedURL + `&quot;&gt;&lt;/iframe&gt;">
		</div></div>`

	var listingRequests, playerRequests, pageRequests atomic.Int32
	client := providerhttp.New(providertest.Client(func(req *http.Request) (int, string) {
		switch req.URL.Host {
		case "api.3cat.cat":
			listingRequests.Add(1)
			return http.StatusOK, listing
		case "api-media.3cat.cat":
			playerRequests.Add(1)
			return http.StatusOK, player
		case "www.3cat.cat":
			pageRequests.Add(1)
			if req.URL.String() == page {
				return http.StatusOK, share
			}
		}
		t.Errorf("unexpected 3Cat request: %s", req.URL)
		return http.StatusNotFound, ""
	}))
	const animeID = "199"
	service := New(client, func(context.Context, string) (catalog.Anime, error) {
		return catalog.Anime{ID: animeID, Title: "Bola de Drac"}, nil
	})
	source, _ := service.source(provider3Cat)
	service.providers = []provider{source}

	listed, err := service.ListEpisode(t.Context(), animeID, "1", string(provider3Cat))
	if err != nil || len(listed.Editions) != 1 || listed.Editions[0].Host.Kind != "external" {
		t.Fatalf("list = %+v, %v", listed, err)
	}
	verified, err := service.verificationSources(animeID)[0].Verify(t.Context(), "1", editionID)
	if !verified || err != nil || pageRequests.Load() != 0 {
		t.Fatalf("availability = %t, %v, sharing page requests = %d", verified, err, pageRequests.Load())
	}
	for range 2 {
		result, err := service.LookupProvider(t.Context(), animeID, "1", string(provider3Cat), editionID)
		if err != nil || len(result.Editions) != 1 || result.Editions[0].Host.Kind != trescat.EmbedKind ||
			result.Editions[0].Host.URL != embedURL || result.Editions[0].PageURL != page {
			t.Fatalf("selected = %+v, %v", result, err)
		}
	}
	if listingRequests.Load() != 1 || playerRequests.Load() != 1 || pageRequests.Load() != 1 {
		t.Errorf("requests = %d listing, %d player, %d sharing",
			listingRequests.Load(), playerRequests.Load(), pageRequests.Load())
	}
}

func TestOfficialCatalanEpisodeVerifiesYouTubeOnlyOnSelection(t *testing.T) {
	const seriesID = "3cat:75816"
	const editionID = "3cat-youtube-w57XU6mTD64"
	const watchURL = "https://www.youtube.com/watch?v=w57XU6mTD64"
	const embedURL = "https://www.youtube.com/embed/w57XU6mTD64"
	const listing = `{"resposta":{"status":"OK","paginacio":{"total_items":1,"pagina_actual":1,"total_pagines":1},"items":{"item":[{"id":6397189,"capitol":1,"nom_friendly":"t1xc1-la-princesa-i-sant-jordi","titol":"T1xC1 - La princesa i Sant Jordi",
		"tipus_contingut":"PPD","data_publicacio":"01/01/2025 09:00:00","data_caducitat":null,
		"puidioma":[{"id":"PU_CATALA","main":true}],"programes":{"programa":[{"id":"75816"}]}}]}}}`
	const oembed = `{"type":"video","provider_name":"YouTube","author_name":"SX3","author_url":"https://www.youtube.com/@SomSX3_","title":"La Princesa i Sant Jordi | Valentina de Montblanc (T1xC1)",
		"html":"<iframe src=\"` + embedURL + `?feature=oembed\" allowfullscreen></iframe>"}`

	sites := &sx3Sites{listing: listing, watchURL: watchURL, oembed: oembed}
	service := New(sites.client(t), func(_ context.Context, id string) (catalog.Anime, error) {
		if id != seriesID {
			t.Errorf("unexpected catalog ID: %q", id)
		}
		return catalog.Anime{ID: id, Title: "Valentina de Montblanc"}, nil
	})

	if _, err := service.ListEpisode(t.Context(), seriesID, "1", string(providerJKAnime)); !errors.Is(err, catalog.ErrInvalidInput) {
		t.Fatalf("official series accepted JKAnime: %v", err)
	}
	listed, err := service.ListEpisode(t.Context(), seriesID, "1", "")
	if err != nil || len(listed.Editions) != 2 || listed.Editions[0].ID != editionID || listed.Editions[0].Host.Kind != "external" || sites.oembeds.Load() != 0 {
		t.Fatalf("list = %+v, %v, YouTube requests = %d", listed, err, sites.oembeds.Load())
	}
	for range 2 {
		selected, err := service.LookupProvider(t.Context(), seriesID, "1", string(provider3Cat), editionID)
		if err != nil || len(selected.Editions) != 1 || selected.Editions[0].Host.Kind != youtube.EmbedKind ||
			selected.Editions[0].Host.URL != embedURL || selected.Editions[0].PageURL != watchURL {
			t.Fatalf("selected = %+v, %v", selected, err)
		}
	}
	wrongChapter, err := service.LookupProvider(t.Context(), seriesID, "2", string(provider3Cat), editionID)
	if err != nil || len(wrongChapter.Editions) != 0 {
		t.Fatalf("an edition from another chapter was returned: %+v, %v", wrongChapter, err)
	}
	if sites.listings.Load() != 1 || sites.oembeds.Load() != 1 {
		t.Errorf("requests = %d listings and %d YouTube, want one of each", sites.listings.Load(), sites.oembeds.Load())
	}
}

// sx3Sites answers the 3Cat listing of Valentina de Montblanc and YouTube's
// oEmbed lookup for one SX3 upload, counting the requests to each site.
type sx3Sites struct {
	listing, watchURL, oembed string
	listings, oembeds         atomic.Int32
}

func (s *sx3Sites) client(t *testing.T) *providerhttp.Client {
	return providerhttp.New(providertest.Client(func(req *http.Request) (int, string) {
		switch req.URL.Host {
		case "api.3cat.cat":
			if req.URL.Path == "/videos" && req.URL.Query().Get("programatv_id") == "75816" {
				s.listings.Add(1)
				return http.StatusOK, s.listing
			}
		case "www.youtube.com":
			if req.URL.Path == "/oembed" && req.URL.Query().Get("url") == s.watchURL {
				s.oembeds.Add(1)
				return http.StatusOK, s.oembed
			}
		}
		t.Errorf("unexpected provider request: %s", req.URL)
		return http.StatusNotFound, ""
	}))
}
