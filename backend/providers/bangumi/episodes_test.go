package bangumi

import (
	"net/http"
	"testing"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/providerhttp"
	"github.com/adelylria/animenow/backend/providers/providertest"
	"github.com/adelylria/animenow/backend/providers/wikidata"
)

func TestBangumiOrderingAndWikidataAmbiguity(t *testing.T) {
	probes := 0
	client := providerhttp.New(providertest.Client(func(r *http.Request) (int, string) {
		switch r.URL.Host {
		case "query-next.wikidata.org":
			probes++
			return 200, `{"results":{"bindings":[{"item":{"value":"Q1"},"bangumi":{"value":"253"},"tmdb":{"value":"12"},"article":{"value":"https://es.wikipedia.org/wiki/Cowboy_Bebop"}},{"item":{"value":"Q1"},"bangumi":{"value":"253"},"tmdb":{"value":"13"},"article":{"value":"https://es.wikipedia.org/wiki/Cowboy_Bebop"}}]}}`
		case "api.bgm.tv":
			if r.URL.Query().Get("subject_id") != "253" {
				t.Error(r.URL)
			}
			return 200, `{"total":2,"data":[{"id":10,"name":"X","ep":1,"sort":13,"type":0},{"id":11,"name_cn":"SP","sort":13.5,"type":1}]}`
		default:
			t.Errorf("unexpected %s", r.URL)
			return 404, ""
		}
	}))
	p, err := Episodes(t.Context(), client, catalog.Mappings{"myanimelist/anime": "1"}, 1)
	if err != nil || p.Total != 2 {
		t.Fatalf("%+v %v", p, err)
	}
	if p.Episodes[0].Number != "1" || p.Episodes[0].SourceOrder != "13" || p.Episodes[1].Number != "" ||
		p.Episodes[1].SourceOrder != "13.5" || p.Episodes[1].Kind != "special" {
		t.Fatal(p.Episodes)
	}
	ids, err := wikidata.ForMAL(t.Context(), client, "1")
	if err != nil || ids.Bangumi != "253" || ids.TMDB != "" || ids.SpanishArticle == "" || probes != 1 {
		t.Fatalf("%+v %v %d", ids, err, probes)
	}
}
