package trescat

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/providerhttp"
	"github.com/adelylria/animenow/backend/providers/providertest"
)

const catalogItem = `{
	"id":6430661,"capitol":626,"tipus_contingut":"PPD","embedable":false,
	"programes":{"programa":[{"id":"201374971"}]},
	"puidioma":[{"id":"PU_CATALA","main":true}]
}`

const page = "https://www.3cat.cat/tv3/sx3/t9xc1-es-colpidor-les-noticies-fan-trontollar-el-nou-mon/video/6430661/"

const player = `{
	"informacio":{"estat":{"actiu":true},"id":6430661,"programa_id":201374971,"capitol":626,"tipus_contingut":"PPD",
		"permalink":"` + page + `","data_emissio":{"utc":"2020-01-01T10:00:00+01:00"},
		"data_caducitat":{"utc":"2090-10-31T23:59:59+01:00"}},
	"idiomes":[{"id":"PU_CATALA","main":true}],"subtitols":[{"id":"CAT_CA"}],
	"media":{"format":"MP4","geo":"ESPANYA","url":[{"active":true,"file":"https://adaptive-es.3catvideos.cat/example.m3u8"}]}
}`

func response(items string) string {
	return `{"resposta":{"status":"OK","items":{"item":[` + items + `]},"paginacio":{"total_items":1}}}`
}

func officialEpisodeResponse(t *testing.T, req *http.Request) (int, string) {
	t.Helper()
	query := req.URL.Query()
	switch req.URL.Host {
	case "api.3cat.cat":
		if query.Get("programatv_id") != "201374971" || query.Get("capitol") != "626" ||
			query.Get("tipus_contingut") != "PPD" || query.Get("items_pagina") != "4" {
			t.Errorf("unexpected listing filter: %v", query)
		}
		return http.StatusOK, response(catalogItem)
	case "api-media.3cat.cat":
		if query.Get("idint") != "6430661" || len(query) != 4 {
			t.Errorf("unexpected player request: %v", query)
		}
		return http.StatusOK, player
	default:
		return http.StatusNotFound, ""
	}
}

func TestLookupOriginalNumberWithOfficialExternalPlayer(t *testing.T) {
	var calls int
	client := providerhttp.New(providertest.Client(func(req *http.Request) (int, string) {
		calls++
		return officialEpisodeResponse(t, req)
	}))
	for range 2 {
		got, err := Lookup(context.Background(), client, catalog.Anime{ID: "12", Title: "One Piece"}, "629")
		if err != nil || len(got) != 1 {
			t.Fatalf("editions = %+v, error = %v", got, err)
		}
		e := got[0]
		if e.ID != "3cat-6430661" || e.Episode != "629" || e.SeriesID != "12" || e.Language != "" || e.Audio != "ca" ||
			e.Host.Kind != "external" || e.PageURL != page || e.Host.URL != page {
			t.Errorf("unexpected edition: %+v", e)
		}
	}
	if calls != 2 {
		t.Errorf("requests across two lookups = %d, want 2", calls)
	}
}

func TestChapterNumbering(t *testing.T) {
	for _, tt := range []struct {
		kitsu, episode  string
		program, number int
	}{
		{"12", "517", 201374971, 516}, {"12", "541", 201374971, 540},
		{"12", "543", 201374971, 541}, {"12", "589", 201374971, 587},
		{"12", "591", 201374971, 588}, {"12", "746", 201374971, 743},
		{"199", "1", 48836, 1}, {"199", "153", 48836, 153},
	} {
		t.Run(tt.kitsu+"-"+tt.episode, func(t *testing.T) {
			c, ok := matchChapter(tt.kitsu, tt.episode)
			if !ok || c.program != tt.program || c.number != tt.number {
				t.Errorf("chapter = %+v, matched = %v", c, ok)
			}
		})
	}
	for _, tt := range []struct{ kitsu, episode string }{
		{"12", "542"}, {"12", "590"}, {"12", "747"}, {"12", "516"}, {"12", "629.5"},
		{"199", "001"}, {"199", "154"}, {"720", "1"}, {"1", "99"},
	} {
		t.Run("unavailable-"+tt.kitsu+"-"+tt.episode, func(t *testing.T) {
			// A mismatched adaptation, crossover or special needs no HTTP request.
			got, err := Lookup(context.Background(), nil, catalog.Anime{ID: tt.kitsu}, tt.episode)
			if err != nil || len(got) != 0 {
				t.Errorf("editions = %+v, error = %v", got, err)
			}
		})
	}
}

func TestLookupRejectsUnavailableOrMismatchedEpisodes(t *testing.T) {
	for _, tt := range []struct {
		name, item, media string
		wantPlayer        bool
	}{
		{"different show in listing", strings.Replace(catalogItem, "201374971", "48836", 1), player, false},
		{"promotional clip", strings.Replace(catalogItem, "PPD", "CLIP", 1), player, false},
		{"ambiguous copies", catalogItem + "," + strings.Replace(catalogItem, "6430661", "123", 1), player, false},
		{"unavailable in region", catalogItem, strings.Replace(player, `"url":[{"active":true`, `"url":[{"active":false`, 1), true},
		{"subtitles only", catalogItem, strings.Replace(player, "PU_CATALA", "PU_JAPONES", 1), true},
		{"wrong player episode", catalogItem, strings.Replace(player, `"capitol":626`, `"capitol":629`, 1), true},
		{"inactive", catalogItem, strings.Replace(player, `"actiu":true`, `"actiu":false`, 1), true},
		{"expired", catalogItem, strings.Replace(player, "2090-10-31", "2020-10-31", 1), true},
		{"future", catalogItem, strings.Replace(player, "2020-01-01", "2090-01-01", 1), true},
		{"changed page identity", catalogItem, strings.Replace(player, "/video/6430661/", "/video/123/", 1), true},
		{"external redirect", catalogItem, strings.Replace(player, "www.3cat.cat/", "www.3cat.cat.example/", 1), true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			called := false
			client := providerhttp.New(providertest.Client(func(req *http.Request) (int, string) {
				if req.URL.Host == "api.3cat.cat" {
					return http.StatusOK, response(tt.item)
				}
				called = true
				return http.StatusOK, tt.media
			}))
			got, err := Lookup(context.Background(), client, catalog.Anime{ID: "12"}, "629")
			if err != nil || len(got) != 0 || called != tt.wantPlayer {
				t.Errorf("editions = %+v, error = %v, queried player = %v", got, err, called)
			}
		})
	}
}

func TestLookupReportsRateLimit(t *testing.T) {
	client := providerhttp.New(providertest.Client(func(*http.Request) (int, string) {
		return http.StatusTooManyRequests, ""
	}))
	got, err := Lookup(context.Background(), client, catalog.Anime{ID: "199"}, "1")
	if !errors.Is(err, providerhttp.ErrRateLimited) || len(got) != 0 {
		t.Errorf("editions = %+v, error = %v", got, err)
	}
}
