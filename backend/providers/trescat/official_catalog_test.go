package trescat

import (
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/providerhttp"
	"github.com/adelylria/animenow/backend/providers/providertest"
)

const (
	officialTestID = "3cat:75816"
	testPoster     = "https://img.3cat.cat/multimedia/jpg/2/4/1776681833042.jpg"
	testThumbnail  = "https://img.3cat.cat/multimedia/jpg/0/2/1776183380220.jpg"
)

const officialProgramFixture = `{"resposta":{"status":"OK","item":{
	"id":75816,"nombonic":"valentina-de-montblanc","titol":"Valentina de Montblanc",
	"entradeta":"Una aventura al castell de Montblanc.",
	"formats":[{"id":"PUFF_SDIBU","main":true}],
	"imatges":[{"rel_name":"img_poster","mida":"MASTER","text":"` + testPoster + `"}]
}}}`

const officialVideoFixture = `{
	"id":6397189,"capitol":1,"tipus_contingut":"PPD","nom_friendly":"t1xc1-la-princesa-i-sant-jordi",
	"titol":"T1xC1 - La princesa i Sant Jordi","data_publicacio":"01/01/2020 08:00:00","data_caducitat":null,
	"programes":{"programa":[{"id":"75816"}]},"puidioma":[{"id":"PU_CATALA","main":true}],
	"imatges":{"imatge":[{"rel_name":"KEYVIDEO","mida":"320x180","text":"` + testThumbnail + `"}]}
}`

func TestOfficialCatalogReadsProgrammeAndReusesPublishedEpisodes(t *testing.T) {
	requests := 0
	client := providerhttp.New(providertest.Client(func(req *http.Request) (int, string) {
		requests++
		if req.URL.Host != "api.3cat.cat" {
			t.Errorf("unexpected host %s", req.URL.Host)
		}
		switch req.URL.Path {
		case "/v2/programestv/75816/":
			return http.StatusOK, officialProgramFixture
		case "/videos":
			if query := req.URL.Query(); query.Get("programatv_id") != "75816" ||
				query.Get("tipus_contingut") != "PPD" || query.Get("capitol") != "" {
				t.Errorf("unexpected listing filter: %v", query)
			}
			return http.StatusOK, response(officialVideoFixture)
		default:
			return http.StatusNotFound, ""
		}
	}))
	show, err := OfficialAnime(t.Context(), client, officialTestID)
	if err != nil || show.ID != officialTestID || show.Title != "Valentina de Montblanc" ||
		show.Description != "Una aventura al castell de Montblanc." || show.Cover != testPoster ||
		show.Format != "tv" || show.EpisodeCount != 1 || show.StartDate != "2020-01-01" {
		t.Fatalf("show = %+v, error = %v", show, err)
	}
	items, err := OfficialEpisodes(t.Context(), client, officialTestID)
	if err != nil || len(items) != 1 {
		t.Fatalf("episodes = %+v, error = %v", items, err)
	}
	want := OfficialEpisode{
		Number: "1", Title: "La princesa i Sant Jordi", VideoID: 6397189,
		PageURL:   playerOrigin + "/3cat/t1xc1-la-princesa-i-sant-jordi/video/6397189/",
		Thumbnail: testThumbnail, AirDate: "2020-01-01",
	}
	if items[0] != want || requests != 2 {
		t.Fatalf("episode = %+v, requests = %d", items[0], requests)
	}
}

func TestOfficialEpisodesExcludeMismatchedOrUnpublishedVideos(t *testing.T) {
	for _, tt := range []struct {
		name string
		item string
	}{
		{"expired", strings.Replace(officialVideoFixture, `"data_caducitat":null`, `"data_caducitat":"02/01/2020 08:00:00"`, 1)},
		{"future", strings.Replace(officialVideoFixture, "01/01/2020", "01/01/2090", 1)},
		{"clip", strings.Replace(officialVideoFixture, "PPD", "CLIP", 1)},
		{"unnumbered clip marked PPD", strings.Replace(officialVideoFixture, `"capitol":1`, `"capitol":-1`, 1)},
		{"other program", strings.Replace(officialVideoFixture, "75816", "75817", 1)},
		{"non-Catalan audio", strings.Replace(officialVideoFixture, "PU_CATALA", "PU_JAPONES", 1)},
		{"unsafe official path", strings.Replace(officialVideoFixture, "t1xc1-la-princesa-i-sant-jordi", "../episode", 1)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			client := providerhttp.New(providertest.Client(func(*http.Request) (int, string) {
				return http.StatusOK, response(tt.item)
			}))
			items, err := OfficialEpisodes(t.Context(), client, officialTestID)
			if err != nil || len(items) != 0 {
				t.Fatalf("episodes = %+v, error = %v", items, err)
			}
		})
	}
}

func TestOfficialProgramRejectsUnsupportedIdentityBeforeHTTP(t *testing.T) {
	if _, err := OfficialAnime(t.Context(), nil, "3cat:75817"); !errors.Is(err, catalog.ErrNotFound) {
		t.Fatalf("error = %v, want not found", err)
	}
}

func TestOfficialCatalogSearchReferences(t *testing.T) {
	for _, tt := range []struct {
		query string
		want  []string
	}{
		{"", []string{officialTestID}},
		{"Valentina de Montblanc", []string{officialTestID}},
		{"  montblanc ", []string{officialTestID}},
		{"Valen", []string{officialTestID}},
		{"Naruto", nil},
		{"de", nil},
		{"...", nil},
	} {
		t.Run(tt.query, func(t *testing.T) {
			if got := OfficialIDs(tt.query); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("programmes = %v, want %v", got, tt.want)
			}
		})
	}
}
