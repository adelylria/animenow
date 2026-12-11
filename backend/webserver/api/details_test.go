package api

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/adelylria/animenow/backend/catalog"
)

// detailsPage is a series page with its information card, a prequel and the
// form of its tabs.
const detailsPage = `<meta property="og:url" content="https://jkanime.net/una-serie-2/">
	<div class="anime_info"><h3>Una serie 2</h3></div>
	<ul><li><span>Generos:</span> <a href="https://jkanime.net/genero/accion/">Accion</a></li>
	<li><span>Episodios:</span> 12</li></ul>
	<div><h3>Temporadas y relacionados</h3><h5>Precuela</h5><a href="https://jkanime.net/una-serie/">Una serie (Serie)</a></div>
	<meta name="csrf-token" content="form"><script>const url='https://jkanime.net/ajax/episodes/42/'</script>`

func TestDetailsOfAPublisherSeries(t *testing.T) {
	client, calls := fixtureClient(t, map[string]string{
		"GET jkanime.net/una-serie-2/":     detailsPage,
		"POST jkanime.net/ajax/personajes": `[{"nombre":"Yeager, Eren","rol":"Principal","info":"<b>Edad:</b> 15"}]`,
	})
	mux := testAPIMux(client, nil)
	const base = "/api/anime/jk%3Auna-serie-2/"

	var related catalog.Related
	readPublishedTestJSON(t, mux, base+"relacionados", &related)
	wantRelated := []catalog.RelatedSeries{{Relation: catalog.Prequel, ID: "jk:una-serie", Title: "Una serie", Format: "tv"}}
	if !reflect.DeepEqual(related.Entries, wantRelated) {
		t.Errorf("related: %+v", related)
	}

	var info catalog.SeriesInfo
	readPublishedTestJSON(t, mux, base+"informacion", &info)
	wantInfo := catalog.SeriesInfo{
		Genres: []catalog.Genre{{Key: "action", Name: "Accion"}}, Episodes: 12, URL: "https://jkanime.net/una-serie-2/",
	}
	if !reflect.DeepEqual(info, wantInfo) {
		t.Errorf("info: %+v", info)
	}

	var cast catalog.Cast
	readPublishedTestJSON(t, mux, base+"personajes", &cast)
	wantCast := catalog.Cast{
		Characters: []catalog.Character{{Name: "Eren Yeager", Role: "main", Description: "Edad: 15"}},
		URL:        "https://jkanime.net/una-serie-2/personajes",
	}
	if !reflect.DeepEqual(cast, wantCast) {
		t.Errorf("cast: %+v", cast)
	}
	// The three sections read the series page once.
	if got := calls(); got["GET jkanime.net/una-serie-2/"] != 1 || got["POST jkanime.net/ajax/personajes"] != 1 {
		t.Errorf("unexpected traffic %v", got)
	}
}

func TestDetailsOfOtherEntries(t *testing.T) {
	client, calls := fixtureClient(t, map[string]string{
		"GET kitsu.app/api/edge/anime/8671/media-relationships": `{"data":[
			{"attributes":{"role":"prequel"},"relationships":{"destination":{"data":{"type":"anime","id":"7442"}}}}],
			"included":[{"type":"anime","id":"7442","attributes":{"canonicalTitle":"Attack on Titan","subtype":"TV"}}]}`,
		"GET kitsu.app/api/edge/anime/99": "",
	})
	mux := testAPIMux(client, nil)
	for _, tc := range []struct {
		path     string
		status   int
		contains string
	}{
		{"8671/relacionados", 200, `{"entries":[{"relation":"prequel","id":"7442","title":"Attack on Titan","format":"TV"}]}`},
		// A catalog entry the catalog does not know has no publisher series.
		{"99/informacion", 404, "No se encontró la ficha"},
		{"99/personajes", 404, "No se encontró la ficha"},
		// The broadcaster's programs have none of the three.
		{"3cat%3A7/relacionados", 200, `{"entries":[]}`},
		{"3cat%3A7/informacion", 200, `{}`},
		{"3cat%3A7/personajes", 200, `{"characters":[]}`},
		{"jk%3A/personajes", 400, ""},
	} {
		res := httptest.NewRecorder()
		mux.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/api/anime/"+tc.path, nil))
		if res.Code != tc.status || !strings.Contains(res.Body.String(), tc.contains) {
			t.Errorf("%s returned %d %s", tc.path, res.Code, res.Body)
		}
	}
	if got := calls(); len(got) != 2 {
		t.Errorf("unexpected traffic %v", got)
	}
}
