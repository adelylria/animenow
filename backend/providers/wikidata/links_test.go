package wikidata

import (
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/adelylria/animenow/backend/providerhttp"
	"github.com/adelylria/animenow/backend/providers/providertest"
)

func TestLookupFailureIsDistinctFromMissingMapping(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   string
		cause  error
	}{
		{"no matching work", 200, `{"results":{"bindings":[]}}`, nil},
		{"missing bindings", 200, `{"error":"query failed"}`, providerhttp.ErrUnavailable},
		{"unavailable", 503, "", providerhttp.ErrUnavailable},
		{"rate limit", 429, "", providerhttp.ErrRateLimited},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := providerhttp.New(providertest.Client(func(*http.Request) (int, string) {
				return tc.status, tc.body
			}))
			links, err := ForMAL(t.Context(), client, "1")
			if links != (Links{}) || !errors.Is(err, tc.cause) || errors.Is(err, ErrLookup) != (tc.cause != nil) {
				t.Errorf("got %+v, %v; want empty links and cause %v", links, err, tc.cause)
			}
		})
	}
}

func TestLookupQueriesMALAndSpanishArticleOnWDQS(t *testing.T) {
	client := providerhttp.New(providertest.Client(func(r *http.Request) (int, string) {
		if r.URL.Host != "query-next.wikidata.org" || r.URL.Path != "/sparql" || r.Header.Get("Accept") != "application/sparql-results+json" {
			t.Errorf("unexpected SPARQL request %s %s", r.URL, r.Header.Get("Accept"))
		}
		query := r.URL.Query().Get("query")
		for _, token := range []string{"PREFIX wdt:", "PREFIX schema:", `?item wdt:P4086 "1"`, "<https://es.wikipedia.org/>"} {
			if !strings.Contains(query, token) {
				t.Errorf("query missing %q", token)
			}
		}
		return http.StatusOK, `{"results":{"bindings":[{"item":{"value":"Q1"},"bangumi":{"value":"253"}}]}}`
	}))
	links, err := ForMAL(t.Context(), client, "1")
	if err != nil || links.Bangumi != "253" {
		t.Errorf("unexpected lookup result %+v, %v", links, err)
	}
}

func TestUniqueLinks(t *testing.T) {
	const article = "https://es.wikipedia.org/wiki/Cowboy_Bebop"
	row := resultRow{Item: binding{"Q1"}, Bangumi: binding{"253"}, Tmdb: binding{"12"}, Tvmaze: binding{"63"}, Article: binding{article}}
	all := Links{Bangumi: "253", TMDB: "12", TVmaze: "63", SpanishArticle: article}
	withoutTMDB := all
	withoutTMDB.TMDB = ""
	otherItem, differentID, missingID := row, row, row
	otherItem.Item = binding{"Q2"}
	differentID.Tmdb = binding{"13"}
	missingID.Tmdb = binding{}
	invalid := resultRow{Item: row.Item, Bangumi: binding{"0"}, Tmdb: binding{"12x"}, Tvmaze: binding{"-4"}, Article: binding{"https://en.wikipedia.org/wiki/Cowboy_Bebop"}}

	for _, tc := range []struct {
		name string
		rows []resultRow
		want Links
	}{
		{"complete", []resultRow{row}, all},
		{"no results", nil, Links{}},
		{"missing work", []resultRow{{Tmdb: row.Tmdb}}, Links{}},
		{"different works", []resultRow{row, otherItem}, Links{}},
		{"conflicting identifier", []resultRow{row, differentID, row}, withoutTMDB},
		{"missing optional property", []resultRow{missingID}, withoutTMDB},
		{"inconsistent missing value", []resultRow{row, missingID}, withoutTMDB},
		{"first value missing", []resultRow{missingID, row}, withoutTMDB},
		{"invalid values", []resultRow{invalid}, Links{}},
		{"reached query limit", slices.Repeat([]resultRow{row}, 8), Links{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := uniqueLinks(tc.rows); got != tc.want {
				t.Errorf("uniqueLinks = %+v, want %+v", got, tc.want)
			}
		})
	}
}
