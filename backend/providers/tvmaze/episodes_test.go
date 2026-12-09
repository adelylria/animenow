package tvmaze

import (
	"net/http"
	"testing"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/providerhttp"
	"github.com/adelylria/animenow/backend/providers/providertest"
)

func TestTVmazeSpecialHasNoInventedNumber(t *testing.T) {
	client := providerhttp.New(providertest.Client(func(r *http.Request) (int, string) {
		switch r.URL.Path {
		case "/lookup/shows":
			if r.URL.Query().Get("thetvdb") != "76885" {
				t.Error("wrong TVDB mapping")
			}
			return 200, `{"id":1121}`
		case "/shows/1121/episodes":
			if r.URL.Query().Get("specials") != "1" {
				t.Error("missing specials")
			}
			return 200, `[{"id":103699,"name":"Asteroid Blues","season":1,"number":1,"type":"regular"},{"id":400180,"name":"The Movie","season":1,"number":null,"type":"significant_special"}]`
		default:
			t.Errorf("unexpected %s", r.URL)
			return 404, ""
		}
	}))
	page, err := Episodes(t.Context(), client, catalog.Mappings{"thetvdb": "76885"}, 1)
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 2 || page.URL != "https://www.tvmaze.com/shows/1121" || page.Episodes[1].Number != "" || page.Episodes[1].Kind != "special" {
		t.Fatalf("wrong page %+v", page)
	}
}
func TestTVmazeScopedSeasonOnly(t *testing.T) {
	client := providerhttp.New(providertest.Client(func(r *http.Request) (int, string) {
		switch r.URL.Path {
		case "/lookup/shows":
			return 200, `{"id":1420}`
		case "/shows/1420/seasons":
			return 200, `[{"id":11,"number":1},{"id":22,"number":2}]`
		case "/seasons/22/episodes":
			return 200, `[{"id":25,"season":2,"number":1,"type":"regular"}]`
		default:
			t.Errorf("unexpected %s", r.URL)
			return 404, ""
		}
	}))
	p, err := Episodes(t.Context(), client, catalog.Mappings{"thetvdb": "267440/2"}, 1)
	if err != nil || p.Total != 1 || p.Episodes[0].Season != "2" {
		t.Fatalf("%+v %v", p, err)
	}
}
