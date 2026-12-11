package kitsu

import (
	"net/http"
	"slices"
	"testing"

	"github.com/adelylria/animenow/backend/catalog"
)

// relationships is Kitsu's answer for an entry related to itself, two anime
// and a manga, with one relation that has no included resource.
const relationships = `{"data":[
	{"attributes":{"role":"sequel"},"relationships":{"destination":{"data":{"type":"anime","id":"13569"}}}},
	{"attributes":{"role":"prequel"},"relationships":{"destination":{"data":{"type":"anime","id":"7442"}}}},
	{"attributes":{"role":"adaptation"},"relationships":{"destination":{"data":{"type":"manga","id":"14916"}}}},
	{"attributes":{"role":"spinoff"},"relationships":{"destination":{"data":{"type":"anime","id":"99"}}}},
	{"attributes":{"role":"summary"},"relationships":{"destination":{"data":{"type":"anime","id":"8671"}}}},
	{"attributes":{"role":"recap"},"relationships":{"destination":{"data":{"type":"anime","id":"47129"}}}}],
"included":[
	{"type":"anime","id":"13569","attributes":{"canonicalTitle":"Attack on Titan Season 3","subtype":"TV","startDate":"2018-07-23","posterImage":{"medium":"https://media.kitsu.app/3.jpg"}}},
	{"type":"anime","id":"7442","attributes":{"canonicalTitle":"Attack on Titan","subtype":"TV","startDate":"2013-04-07"}},
	{"type":"manga","id":"14916","attributes":{"slug":"attack-on-titan"}},
	{"type":"anime","id":"8671","attributes":{"canonicalTitle":"Attack on Titan Season 2"}},
	{"type":"anime","id":"47129","attributes":{"canonicalTitle":"10-pun de Oitsukeru","subtype":"ONA","startDate":"2018-07-02"}}]}`

func TestRelatedReadsTheAnimeAndRemembersThem(t *testing.T) {
	calls := 0
	provider := withTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		q := r.URL.Query()
		if r.URL.Path != "/api/edge/anime/8671/media-relationships" || q.Get("include") != "destination" ||
			q.Get("sort") != "role" || q.Get("fields[anime]") != animeFields {
			t.Errorf("unexpected request %s", r.URL)
		}
		return httpResult(http.StatusOK, relationships), nil
	})
	got, err := provider.Related(t.Context(), "8671")
	want := []catalog.RelatedSeries{
		{Relation: catalog.Sequel, ID: "13569", Title: "Attack on Titan Season 3", Format: "TV", StartDate: "2018-07-23"},
		{Relation: catalog.Prequel, ID: "7442", Title: "Attack on Titan", Format: "TV", StartDate: "2013-04-07"},
		{Relation: catalog.OtherRelation, ID: "47129", Title: "10-pun de Oitsukeru", Format: "ONA", StartDate: "2018-07-02"},
	}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("got %+v, %v", got, err)
	}
	// Opening a related ficha reads the anime Kitsu already sent.
	anime, err := provider.Anime(t.Context(), "13569")
	if err != nil || anime.Title != "Attack on Titan Season 3" || anime.Cover != "https://media.kitsu.app/3.jpg" || calls != 1 {
		t.Errorf("remembered anime: %+v, %v after %d requests", anime, err, calls)
	}
}

func TestRelatedRejectsUnreadableAnswers(t *testing.T) {
	provider := withTransport(func(*http.Request) (*http.Response, error) {
		return httpResult(http.StatusOK, `{"errors":[]}`), nil
	})
	if _, err := provider.Related(t.Context(), "8671"); err != catalog.ErrUnavailable {
		t.Errorf("an answer without data: %v", err)
	}
	if _, err := provider.Related(t.Context(), "jk:una-serie"); err != catalog.ErrInvalidInput {
		t.Errorf("a publisher ID: %v", err)
	}
}
