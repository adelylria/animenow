package trescat

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/providerhttp"
	"github.com/adelylria/animenow/backend/providers/providertest"
)

func TestLiveListingPageUsesOnlyProgramMetadata(t *testing.T) {
	first := strings.Replace(catalogItem, `"embedable":false`, `"nom_friendly":"one-piece-629",
		"titol":"T9xC1 - Notícies","titol_promo":"Torna One Piece","data_publicacio":"01/01/2020 00:00:00",
		"data_caducitat":"31/12/2090 23:59:59"`, 1)
	var requests []string
	client := providerhttp.New(providertest.Client(func(r *http.Request) (int, string) {
		query := r.URL.Query()
		if r.URL.Host != "api.3cat.cat" || query.Get("capitol") != "" || query.Get("ordre") != "capitol" ||
			query.Get("programatv_id") != "201374971" || query.Get("items_pagina") != "20" {
			t.Errorf("unexpected list request %s", r.URL)
		}
		page := query.Get("pagina")
		requests = append(requests, page)
		var rows []string
		switch page {
		case "1":
			rows = []string{
				first,
				strings.Replace(first, "31/12/2090", "31/12/2010", 1),
				strings.Replace(first, "01/01/2020", "01/01/2091", 1),
				strings.Replace(first, "201374971", "48836", 1),
				strings.Replace(first, "PU_CATALA", "PU_JAPONES", 1),
				strings.Replace(first, `"capitol":626`, `"capitol":-1`, 1),
				strings.Replace(first, "one-piece-629", "../unrelated", 1),
			}
		case "2":
			rows = []string{strings.Replace(first, `"capitol":626`, `"capitol":627`, 1)}
		default:
			t.Errorf("unexpected page %q", page)
		}
		return 200, `{"resposta":{"status":"OK","items":{"item":[` + strings.Join(rows, ",") +
			`]},"paginacio":{"pagina_actual":` + page + `,"total_pagines":2}}}`
	}))
	show := catalog.Anime{ID: "12", Title: "One Piece"}
	for range 2 {
		list, err := List(t.Context(), client, show, "")
		if err != nil || len(list.Editions) != 1 || list.Next != "2" {
			t.Fatalf("list = %+v, error %v", list, err)
		}
		item := list.Editions[0]
		if item.ID != "3cat-6430661" || item.Episode != "629" || item.EpisodeTitle != "Notícies" ||
			item.Host.Kind != "external" || item.Host.URL != "https://www.3cat.cat/tv3/sx3/one-piece-629/video/6430661/" {
			t.Fatalf("unexpected edition %+v", item)
		}
	}
	second, err := List(t.Context(), client, show, "2")
	if err != nil || len(second.Editions) != 1 || second.Editions[0].Episode != "630" || second.Next != "" {
		t.Fatalf("page two = %+v, error %v", second, err)
	}
	if strings.Join(requests, ",") != "1,2" {
		t.Errorf("queried pages: %v", requests)
	}
}

func TestListRejectsInvalidCursorsAndSkipsUnsupportedShows(t *testing.T) {
	for _, cursor := range []string{"-1", "0", "01", "ftp://other", "99999999999999999999"} {
		t.Run(cursor, func(t *testing.T) {
			_, err := List(t.Context(), nil, catalog.Anime{ID: "199"}, cursor)
			if !errors.Is(err, providerhttp.ErrInvalidInput) {
				t.Errorf("got %v", err)
			}
		})
	}
	got, err := List(t.Context(), nil, catalog.Anime{ID: "720"}, "")
	if err != nil || len(got.Editions) != 0 || got.Next != "" {
		t.Errorf("unexpected listing %+v, %v", got, err)
	}
}
