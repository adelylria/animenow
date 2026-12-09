package directory

import (
	"errors"
	"net/http"
	"reflect"
	"testing"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/providerhttp"
	"github.com/adelylria/animenow/backend/providers/bangumi"
	"github.com/adelylria/animenow/backend/providers/providertest"
	"github.com/adelylria/animenow/backend/providers/tvmaze"
)

func TestEpisodeGuidesDiscoverWithoutQueryingExternalGuides(t *testing.T) {
	t.Setenv("ANIMENOW_TMDB_TOKEN", "")
	requests := 0
	s := New(providerhttp.New(providertest.Client(func(r *http.Request) (int, string) {
		requests++
		if r.URL.Path != "/api/edge/anime/1/mappings" {
			t.Errorf("unexpected discovery request %s", r.URL)
		}
		return 200, `{"data":[{"attributes":{"externalSite":"myanimelist/anime","externalId":"1"}},{"attributes":{"externalSite":"thetvdb","externalId":"76885"}}]}`
	})))
	for range 2 {
		sources, err := s.Sources(t.Context(), "1")
		if err != nil {
			t.Fatal(err)
		}
		var ids []string
		for _, source := range sources {
			ids = append(ids, source.ID)
		}
		if !reflect.DeepEqual(ids, []string{"kitsu", "tvmaze", "bangumi", "jikan"}) {
			t.Fatal(ids)
		}
	}
	if requests != 1 {
		t.Fatalf("got %d requests for two visits", requests)
	}
}

func TestGuideFailureDoesNotBlockOtherMappings(t *testing.T) {
	client := providerhttp.New(providertest.Client(func(r *http.Request) (int, string) {
		switch r.URL.Host {
		case "query-next.wikidata.org":
			return 503, "busy"
		case "api.tvmaze.com":
			return 200, `[]`
		default:
			t.Errorf("unexpected %s", r.URL)
			return 404, ""
		}
	}))
	if _, err := bangumi.Episodes(t.Context(), client, catalog.Mappings{"myanimelist/anime": "1"}, 1); !errors.Is(err, catalog.ErrUnavailable) {
		t.Fatal(err)
	}
	result, err := tvmaze.Episodes(t.Context(), client, catalog.Mappings{"tvmaze": "1121"}, 1)
	if err != nil || result.Episodes == nil || result.Total != 0 {
		t.Fatalf("%+v %v", result, err)
	}
}

func TestSpanishIntroductionSharesMappingsAndIsLoadedOnDemand(t *testing.T) {
	requests := map[string]int{}
	const article = "https://es.wikipedia.org/wiki/Cowboy_Bebop"
	service := New(providerhttp.New(providertest.Client(func(r *http.Request) (int, string) {
		requests[r.URL.Host]++
		switch r.URL.Host {
		case "kitsu.app":
			return 200, `{"data":[{"attributes":{"externalSite":"myanimelist/anime","externalId":"1"}}]}`
		case "query-next.wikidata.org":
			return 200, `{"results":{"bindings":[{"item":{"value":"Q1"},"article":{"value":"` + article + `"}}]}}`
		case "es.wikipedia.org":
			if r.URL.Query().Get("titles") != "Cowboy_Bebop" || r.URL.Query().Get("exintro") != "1" {
				t.Error("unexpected extract parameters", r.URL)
			}
			return 200, `{"query":{"pages":[{"extract":"Una serie de anime."}]}}`
		default:
			t.Errorf("unexpected request %s", r.URL)
			return 404, ""
		}
	})))
	if _, err := service.Sources(t.Context(), "1"); err != nil {
		t.Fatal(err)
	}
	if len(requests) != 1 || requests["kitsu.app"] != 1 {
		t.Fatal("discovery loaded an introduction", requests)
	}
	for range 2 {
		intro, err := service.Introduction(t.Context(), "1")
		if err != nil || intro.Text != "Una serie de anime." || intro.URL != article {
			t.Fatalf("unexpected introduction %+v, error %v", intro, err)
		}
	}
	want := map[string]int{"kitsu.app": 1, "query-next.wikidata.org": 1, "es.wikipedia.org": 1}
	if !reflect.DeepEqual(requests, want) {
		t.Errorf("requests after two introductions: got %v, want %v", requests, want)
	}
}
