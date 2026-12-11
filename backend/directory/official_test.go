package directory

import (
	"net/http"
	"net/url"
	"sync/atomic"
	"testing"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/providerhttp"
	"github.com/adelylria/animenow/backend/providers/providertest"
)

func TestCatalogueKeepsOfficialEntriesSeparateFromKitsuPagination(t *testing.T) {
	for _, tt := range []struct {
		name, query  string
		page         int
		unavailable  bool
		wantOfficial int
		wantKitsu    int
		wantNext     bool
		sort         string // An order alone narrows nothing.
	}{
		{"initial page", "", 1, false, 1, 150, true, ""},
		{"later page", "", 2, false, 0, 150, true, ""},
		{"unrelated search", "Naruto", 1, false, 0, 150, true, ""},
		{"official search with Kitsu unavailable", "Valentina de Montblanc", 1, true, 1, 0, false, ""},
		{"initial page in another order", "", 1, false, 1, 150, true, catalog.SortPopular},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var officialRequests atomic.Int32
			client := officialCatalogueClient(t, tt.unavailable, &officialRequests)
			result, err := New(client).Catalog(t.Context(), tt.query, catalog.Filter{Sort: tt.sort}, tt.page)
			if err != nil || len(result.OfficialEntries) != tt.wantOfficial || result.Entries == nil ||
				result.Page != tt.page || result.Total != tt.wantKitsu || result.HasNext != tt.wantNext {
				t.Fatalf("catalogue = %+v, error = %v", result, err)
			}
			if got := officialRequests.Load(); got != int32(2*tt.wantOfficial) {
				t.Fatalf("official requests = %d, want %d", got, 2*tt.wantOfficial)
			}
		})
	}
}

func TestFilteredCatalogueSkipsOfficialProgramsAndFiltersKitsu(t *testing.T) {
	var query url.Values
	client := providerhttp.New(providertest.Client(func(req *http.Request) (int, string) {
		if req.URL.Host != "kitsu.app" {
			t.Errorf("unexpected catalogue host %s", req.URL.Host)
			return http.StatusNotFound, ""
		}
		query = req.URL.Query()
		return http.StatusOK, `{"data":[],"meta":{"count":3}}`
	}))
	filter := catalog.Filter{Genre: "slice-of-life", Demographic: "seinen", Season: "spring", Year: 2020}
	result, err := New(client).Catalog(t.Context(), "", filter, 1)
	if err != nil || len(result.OfficialEntries) != 0 || result.Total != 3 {
		t.Fatalf("filtered catalogue = %+v (%v)", result, err)
	}
	for key, want := range map[string]string{
		"filter[categories]": "slice-of-life,seinen", "filter[season]": "spring", "filter[seasonYear]": "2020",
		"filter[status]": "current,finished", "sort": "-startDate,popularityRank",
	} {
		if got := query.Get(key); got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
}

// officialCatalogueClient answers Kitsu with 150 results, or with an outage,
// and 3Cat with Valentina de Montblanc's program, counting the 3Cat requests.
func officialCatalogueClient(t *testing.T, kitsuUnavailable bool, officialRequests *atomic.Int32) *providerhttp.Client {
	return providerhttp.New(providertest.Client(func(req *http.Request) (int, string) {
		switch req.URL.Host {
		case "kitsu.app":
			if kitsuUnavailable {
				return http.StatusServiceUnavailable, ""
			}
			return http.StatusOK, `{"data":[],"meta":{"count":150},"links":{"next":"next"}}`
		case "api.3cat.cat":
			officialRequests.Add(1)
			return officialCatalogueResponse(req.URL.Path)
		}
		t.Errorf("unexpected catalogue host %s", req.URL.Host)
		return http.StatusNotFound, ""
	}))
}

func officialCatalogueResponse(path string) (int, string) {
	switch path {
	case "/v2/programestv/75816/":
		return http.StatusOK, `{"resposta":{"status":"OK","item":{"id":75816,"nombonic":"valentina-de-montblanc","titol":"Valentina de Montblanc"}}}`
	case "/videos":
		return http.StatusOK, `{"resposta":{"status":"OK","items":{"item":[]},"paginacio":{"total_items":0}}}`
	}
	return http.StatusNotFound, ""
}
