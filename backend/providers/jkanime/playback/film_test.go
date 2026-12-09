package playback

import (
	"net/http"
	"testing"
	"testing/synctest"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/providerhttp"
	"github.com/adelylria/animenow/backend/providers/providertest"
)

func TestPublishedSingleEpisodeFilmConfirmsOneRelease(t *testing.T) {
	for _, tc := range []singleEpisodeFilmFixture{
		{"one episode with exact date and title", "Paper Swords", 1, "08 de Agosto de 2026", "1", true},
		{"unknown Kitsu episode count", "Paper Swords", 0, "08 de Agosto de 2026", "1", false},
		{"streaming series with more episodes", "Paper Swords", 1, "08 de Agosto de 2026", "3", false},
		{"different date", "Paper Swords", 1, "09 de Agosto de 2026", "1", false},
		{"known alternate title alone", "Glass Shields", 1, "08 de Agosto de 2026", "1", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, tc.assertPublished)
		})
	}
}

type singleEpisodeFilmFixture struct {
	name      string
	title     string
	count     int
	date      string
	published string
	want      bool
}

func (tc singleEpisodeFilmFixture) assertPublished(t *testing.T) {
	var episodes bool
	client := providerhttp.New(providertest.Client(func(r *http.Request) (int, string) {
		switch r.URL.Path {
		case "/paper-swords/":
			body := matchingSeriesPage(scheduledMatch{slug: "paper-swords", title: tc.title}, "42", tc.date, "Paper Swords")
			return http.StatusOK, body + "<li>Episodios: " + tc.published + "</li>"
		case "/directorio":
			if tc.want {
				t.Error("an already confirmed slug should not need the directory")
			}
			return http.StatusOK, `<script>var animes = {"current_page":1,"last_page":1,"data":[]};</script>`
		case "/ajax/episodes/42/1":
			episodes = true
			return http.StatusOK, `{"current_page":1,"last_page":1,"per_page":16,"total":1,"data":[{"id":11,"number":1}]}`
		}
		return http.StatusNotFound, ""
	}))
	anime := catalog.Anime{ID: "42", Title: "Paper Swords", Format: "movie", Status: "finished",
		StartDate: "2026-08-08", EpisodeCount: tc.count}
	result, err := PublishedTotal(t.Context(), client, anime)
	if err != nil || episodes != tc.want || (result.Total == 1) != tc.want {
		t.Errorf("episode index requested %t, count %+v, err %v", episodes, result, err)
	}
}
