package kitsu

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/providerhttp"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func withTransport(f roundTripFunc) *Provider {
	return New(providerhttp.New(&http.Client{Transport: f}))
}

func httpResult(status int, content string) *http.Response {
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(content)), Header: make(http.Header)}
}

func cowboyBebopResponse(t *testing.T, r *http.Request) (*http.Response, error) {
	t.Helper()
	if r.Header.Get("Accept") != "application/vnd.api+json" {
		t.Errorf("wrong Accept header %q", r.Header.Get("Accept"))
	}
	switch r.URL.Path {
	case "/api/edge/anime":
		q := r.URL.Query()
		if q.Has("filter[status]") || q.Has("sort") {
			t.Errorf("text search should include all statuses in relevance order: %v", q)
		}
		if q.Get("filter[text]") != "cowboy bebop" || q.Get("page[offset]") != "20" || q.Get("page[limit]") != "20" {
			t.Errorf("unexpected catalog query: %v", q)
		}
		return httpResult(200, `{"data":[{"id":"1","attributes":{"canonicalTitle":"Cowboy Bebop","posterImage":{"medium":"https://media.kitsu.app/s.jpg","large":"https://media.kitsu.app/l.jpg"},"description":"Serie","synopsis":null,"subtype":"TV","startDate":"1998-04-03"}}],"meta":{"count":30},"links":{}}`), nil
	case "/api/edge/anime/1/episodes":
		if r.URL.Query().Get("page[offset]") != "100" {
			t.Error("did not jump directly to requested episode page")
		}
		return httpResult(200, `{"data":[{"id":"31","attributes":{"number":101.5,"seasonNumber":null,"canonicalTitle":null,"titles":{"en":"Special"}}}],"meta":{"count":1410},"links":{"next":"next"}}`), nil
	default:
		t.Errorf("unexpected upstream call: %s", r.URL)
		return httpResult(404, ""), nil
	}
}

func TestBrowsePaginatesReleasedAnimeInPremiereOrder(t *testing.T) {
	s := withTransport(func(r *http.Request) (*http.Response, error) {
		q := r.URL.Query()
		if q.Get("sort") != "-startDate,popularityRank" || q.Get("filter[status]") != "current,finished" || q.Has("filter[text]") {
			t.Errorf("wrong order or filters for browsing: %v", q)
		}
		if q.Get("page[offset]") != "20" || q.Get("page[limit]") != "20" {
			t.Errorf("unexpected page: %v", q)
		}
		return httpResult(200, `{"data":[{"id":"25","attributes":{"startDate":"2026-10-25"}},{"id":"10","attributes":{"startDate":"2026-10-20"}}],"meta":{"count":22},"links":{}}`), nil
	})
	page, err := s.Catalog(t.Context(), "  ", catalog.Filter{}, 2)
	if err != nil || page.Total != 22 || page.HasNext || len(page.Entries) != 2 {
		t.Fatalf("unexpected page %+v, error %v", page, err)
	}
	if page.Entries[0].StartDate != "2026-10-25" || page.Entries[1].StartDate != "2026-10-20" {
		t.Errorf("unexpected premiere dates: %+v", page.Entries)
	}
}

func TestKitsuPagePrimesDetailAndPreservesEpisodeNumbers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var requests int
		s := withTransport(func(r *http.Request) (*http.Response, error) {
			requests++
			return cowboyBebopResponse(t, r)
		})
		p, err := s.Catalog(t.Context(), "  COWBOY   Bebop ", catalog.Filter{}, 2)
		if err != nil || len(p.Entries) != 1 || p.Total != 30 || p.HasNext {
			t.Fatalf("catalog: %+v %v", p, err)
		}
		entry := p.Entries[0]
		if entry.Title != "Cowboy Bebop" || entry.Format != "TV" || entry.Description != "Serie" || entry.Cover != "https://media.kitsu.app/s.jpg" {
			t.Fatalf("metadata missing: %+v", entry)
		}
		d, err := s.Anime(t.Context(), entry.ID)
		if err != nil || d.Title != entry.Title || d.Cover != "https://media.kitsu.app/l.jpg" {
			t.Fatalf("detail from catalog: %+v %v", d, err)
		}
		page, err := s.KitsuEpisodes(t.Context(), d.ID, 6)
		if err != nil || !page.HasNext || page.Total != 1410 || len(page.Episodes) != 1 {
			t.Fatalf("episodes: %+v %v", page, err)
		}
		ep := page.Episodes[0]
		if ep.Title != "Special" || ep.Season != "" || ep.Number != "101.5" || requests != 2 {
			t.Fatalf("episode=%+v requests=%d", ep, requests)
		}
	})
}

func TestCatalogCardMetadataUsesOneCollectionRequest(t *testing.T) {
	var requests int
	source := withTransport(func(r *http.Request) (*http.Response, error) {
		requests++
		fields := strings.Split(r.URL.Query().Get("fields[anime]"), ",")
		for _, field := range []string{"subtype", "status", "titles", "abbreviatedTitles", "episodeCount", "slug"} {
			if !slices.Contains(fields, field) {
				t.Errorf("missing collection field %s", field)
			}
		}
		return httpResult(200, `{"data":[
			{"id":"1","attributes":{"subtype":"ONA","status":"finished","episodeCount":1,"slug":"serie-finalizada"}},
			{"id":"2","attributes":{"canonicalTitle":"Serie actual","titles":{"ja_jp":"日本語の題名","en_jp":"  Título alternativo  ","en":"Serie actual","other":" "},"abbreviatedTitles":["título alternativo"," Alias corto ","Alias corto",""],"status":"current"}},
			{"id":"3","attributes":{"status":"unrecognized"}},
			{"id":"4","attributes":{}}
		]}`), nil
	})
	page, err := source.Catalog(t.Context(), "", catalog.Filter{}, 1)
	if err != nil {
		t.Fatal(err)
	}
	want := []catalog.Anime{
		{ID: "1", Format: "ONA", Status: "finished", AlternateTitles: []string{}, EpisodeCount: 1, CatalogSlug: "serie-finalizada"},
		{ID: "2", Title: "Serie actual", Status: "current", AlternateTitles: []string{"Título alternativo", "日本語の題名", "Alias corto"}},
		{ID: "3", AlternateTitles: []string{}}, {ID: "4", AlternateTitles: []string{}},
	}
	if !reflect.DeepEqual(page.Entries, want) {
		t.Fatalf("unexpected card metadata: %+v", page.Entries)
	}
	for _, entry := range want {
		detail, err := source.Anime(t.Context(), entry.ID)
		if err != nil || !reflect.DeepEqual(detail, entry) {
			t.Errorf("cached detail %s: %+v, %v", entry.ID, detail, err)
		}
	}
	cardJSON, err := json.Marshal(page.Entries[1])
	if err != nil || strings.Contains(string(cardJSON), "Alias corto") {
		t.Errorf("alternate titles should stay internal: %s (%v)", cardJSON, err)
	}
	if requests != 1 {
		t.Errorf("got %d upstream requests for a page and its cached details", requests)
	}
}

func TestKitsuMappingsIgnoreConflictingExternalIDs(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := withTransport(func(r *http.Request) (*http.Response, error) {
			if r.URL.Query().Get("page[offset]") == "20" {
				return httpResult(200, `{"data":[{"attributes":{"externalSite":"thetvdb","externalId":"222"}}]}`), nil
			}
			return httpResult(200, `{"data":[{"attributes":{"externalSite":"thetvdb","externalId":"111"}},{"attributes":{"externalSite":"myanimelist/anime","externalId":"1"}}],"links":{"next":"later"}}`), nil
		})
		got, err := s.Mappings(t.Context(), "1")
		if err != nil || len(got) != 1 || got["myanimelist/anime"] != "1" {
			t.Fatalf("mappings: %v %v", got, err)
		}
	})
}

func TestKitsuValidation(t *testing.T) {
	s := New(providerhttp.New(nil))
	for _, id := range []string{"", "-2", "0", "1/episodes", "https://example.org", "1?x=y", "01"} {
		if _, err := s.Anime(t.Context(), id); !errors.Is(err, catalog.ErrInvalidInput) {
			t.Errorf("unexpected result for id %q: %v", id, err)
		}
	}
	if _, err := s.Catalog(t.Context(), "test", catalog.Filter{}, 0); !errors.Is(err, catalog.ErrInvalidInput) {
		t.Error(err)
	}
	if got := coverURL("https://media.kitsu.app.example.org/a.jpg", "https://media.kitsu.io/b.jpg"); got != "https://media.kitsu.io/b.jpg" {
		t.Errorf("unexpected poster origin: %q", got)
	}
}

func TestBucketPostersUseTheMediaHost(t *testing.T) {
	const bucket = "https://kitsu-production-media.s3.us-west-002.backblazeb2.com"
	signed := bucket + "/anime/poster_image/bb218dd0.jpg?X-Amz-Date=20261220T122707Z&X-Amz-Expires=900&X-Amz-Signature=7255"
	poster := kitsuAnime{}
	poster.PosterImage.Original = signed
	// Newer entries only have the original size, so it serves the card too.
	for _, detail := range []bool{false, true} {
		if got := poster.anime("51234", detail).Cover; got != "https://media.kitsu.app/anime/poster_image/bb218dd0.jpg" {
			t.Errorf("detail %v: got %q", detail, got)
		}
	}
	rejected := []string{
		"http://kitsu-production-media.s3.us-west-002.backblazeb2.com/anime/a.jpg",
		"https://other-media.s3.us-west-002.backblazeb2.com/anime/a.jpg",
		"https://kitsu-production-media.s3.us-west-002.backblazeb2.com.example.org/anime/a.jpg",
		"https://user@kitsu-production-media.s3.us-west-002.backblazeb2.com/anime/a.jpg",
	}
	if got := coverURL(append(rejected, bucket+"/anime/b%20c.jpg")...); got != "https://media.kitsu.app/anime/b%20c.jpg" {
		t.Errorf("unexpected poster: %q", got)
	}
}
