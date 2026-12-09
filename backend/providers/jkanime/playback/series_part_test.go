package playback

import (
	"net/http"
	"testing"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/providerhttp"
	"github.com/adelylria/animenow/backend/providers/providertest"
)

func TestFirstPartRejectsOutOfRangePlaybackWithoutRequest(t *testing.T) {
	anime := catalog.Anime{ID: "49889", Title: "Shiguang Dailiren III Part 1", CatalogSlug: "shiguang-dailiren-iii",
		StartDate: "2026-08-14", Format: "ONA", Status: "finished", EpisodeCount: 12}
	client := providerhttp.New(providertest.Client(func(r *http.Request) (int, string) {
		t.Errorf("unexpected upstream playback request %s", r.URL.Path)
		return http.StatusNotFound, ""
	}))
	for _, number := range []string{"0", "12.5", "13"} {
		items, err := Advertised(t.Context(), client, anime, number)
		if err != nil || len(items) != 0 {
			t.Errorf("episode %s: got %d editions, %v", number, len(items), err)
		}
	}
}
