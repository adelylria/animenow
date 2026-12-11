package api

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/providers/providertest"
	"github.com/adelylria/animenow/backend/providers/wikidata"
)

func TestMappingTimeoutIdentifiesWikidata(t *testing.T) {
	res := httptest.NewRecorder()
	writeCatalogError(res, errors.Join(wikidata.ErrLookup, catalog.ErrUnavailable, context.DeadlineExceeded))
	if res.Code != http.StatusGatewayTimeout || !strings.Contains(res.Body.String(), "Wikidata") {
		t.Errorf("mapping timeout: got %d %s", res.Code, res.Body)
	}
}

// JKAnime's ranking with one series being watched.
const (
	rankingCover = "https://cdn.jkdesa.com/assets/images/animes/image/una-serie.jpg"
	rankingPage  = `<div class="row page_mirando"><div class="anime__item">
		<a href="/una-serie/"><div class="anime__item__pic" data-setbg="` + rankingCover + `"><span class="tags">14304 usuarios</span></div></a>
		<h5><a href="/una-serie/">Una serie</a></h5></div></div>`
)

func TestPopularListsTheSeriesBeingWatched(t *testing.T) {
	client, _ := fixtureClient(t, map[string]string{"GET jkanime.net/ranking": rankingPage})
	var popular catalog.Ranking
	readPublishedTestJSON(t, testAPIMux(client, nil), "/api/populares", &popular)
	want := []catalog.RankedSeries{{Title: "Una serie", Slug: "una-serie", Cover: rankingCover, Watching: 14304}}
	if !slices.Equal(popular.Entries, want) {
		t.Errorf("popular: %+v", popular)
	}

	// A page JKAnime has changed reads as an unavailable source.
	changed, _ := fixtureClient(t, map[string]string{"GET jkanime.net/ranking": "<html><title>Ranking</title></html>"})
	res := httptest.NewRecorder()
	testAPIMux(changed, nil).ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/api/populares", nil))
	if res.Code != http.StatusServiceUnavailable || !strings.Contains(res.Body.String(), "no está disponible") {
		t.Errorf("changed ranking: got %d %s", res.Code, res.Body)
	}
}

func TestScheduleSeriesRoutesUseOnePublisherIdentity(t *testing.T) {
	const id = "jk%3Aother-title-s2"
	const series = "https://jkanime.net/other-title-s2/"
	const form = `<meta property="og:url" content="` + series + `"><div class="anime_info">
		<h3>Un título distinto II</h3><p class="scroll">Segunda temporada.</p></div>
		<meta name="csrf-token" content="form"><script>const url='https://jkanime.net/ajax/episodes/42/'</script>`
	const index = `{"current_page":1,"last_page":1,"per_page":16,"total":1,"data":[{"id":11,"number":2.5,"title":"Especial"}]}`
	calls := make(map[string]int)
	client := providertest.Client(func(r *http.Request) (int, string) {
		calls[r.URL.String()]++
		switch r.URL.String() {
		case series:
			return 200, form
		case series + "2.5/":
			return 200, `<div id="marcar_visto" data-anime="other-title-s2" data-numero="2.5"></div>`
		case "https://jkanime.net/ajax/episodes/42/1":
			return 200, index
		default:
			t.Errorf("unexpected publisher request: %s", r.URL)
			return 404, ""
		}
	})
	mux := testAPIMux(client, nil)
	for _, tc := range []struct {
		path     string
		status   int
		contains string
	}{
		{id, 200, `"id":"jk:other-title-s2"`},
		{id + "/episode-index?number=2.5", 200, `"number":"2.5"`},
		{id + "/playback/list?episode=2.5", 200, `"editions":[]`},
		{id + "/playback/list?provider=jkanime&episode=2.5", 200, `"editions":[]`},
		{id + "/sources", 200, `"sources":[]`},
		{id + "/introduccion", 200, `"text":""`},
		{id + "/playback/list?provider=3cat", 400, ""},
		{id + "/playback/list?episode=2.5&provider=pokemon", 400, ""},
		{"jk%3A", 400, ""},
		{"jk%3Awrong%2Fseason", 400, ""},
	} {
		res := httptest.NewRecorder()
		mux.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/api/anime/"+tc.path, nil))
		if res.Code != tc.status || !strings.Contains(res.Body.String(), tc.contains) {
			t.Errorf("%s returned %d %s", tc.path, res.Code, res.Body)
		}
	}
	if len(calls) != 3 || calls[series] != 1 || calls[series+"2.5/"] != 1 {
		t.Errorf("unexpected upstream traffic: %v", calls)
	}
}
