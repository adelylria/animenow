package tmdb

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/providerhttp"
	"github.com/adelylria/animenow/backend/providers/providertest"
)

func TestTMDBFetchesOnlyIntersectingSeasons(t *testing.T) {
	t.Setenv("ANIMENOW_TMDB_TOKEN", "test")
	client := providerhttp.New(providertest.Client(func(r *http.Request) (int, string) {
		if r.Header.Get("Authorization") != "Bearer test" {
			t.Error("missing app token")
		}
		if r.URL.Query().Get("language") != "es-ES" {
			t.Error("missing preferred language")
		}
		switch r.URL.Path {
		case "/3/tv/30991":
			return 200, `{"seasons":[{"season_number":0,"episode_count":3},{"season_number":1,"episode_count":20},{"season_number":2,"episode_count":24}]}`
		case "/3/tv/30991/season/2":
			var rows []map[string]int
			for i := 1; i <= 24; i++ {
				rows = append(rows, map[string]int{"id": 100 + i, "episode_number": i})
			}
			body, _ := json.Marshal(map[string]any{"episodes": rows})
			return 200, string(body)
		default:
			t.Errorf("unneeded request %s", r.URL)
			return 404, ""
		}
	}))
	result, err := Episodes(t.Context(), client, catalog.Mappings{"tmdb/tv": "30991"}, 2)
	if err != nil || result.Total != 47 || !result.HasNext || len(result.Episodes) != 20 || result.Episodes[0].Season != "2" || result.Episodes[0].Number != "1" {
		t.Fatalf("%+v %v", result, err)
	}
}
