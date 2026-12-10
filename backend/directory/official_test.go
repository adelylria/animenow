package directory

import (
	"net/http"
	"sync/atomic"
	"testing"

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
	}{
		{"initial page", "", 1, false, 1, 150, true},
		{"later page", "", 2, false, 0, 150, true},
		{"unrelated search", "Naruto", 1, false, 0, 150, true},
		{"official search with Kitsu unavailable", "Valentina de Montblanc", 1, true, 1, 0, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var officialRequests atomic.Int32
			client := officialCatalogueClient(t, tt.unavailable, &officialRequests)
			result, err := New(client).Catalog(t.Context(), tt.query, tt.page)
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
