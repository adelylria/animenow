package tenrai

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/providerhttp"
	"github.com/adelylria/animenow/backend/providers/providertest"
)

func episodesResponse(t *testing.T, r *http.Request) (int, string) {
	t.Helper()
	if r.URL.Host != "api.tenrai.org" || r.URL.Path != "/v1/anime/21/episodes" {
		t.Errorf("unexpected Tenrai endpoint: %s", r.URL)
		return http.StatusNotFound, ""
	}
	nativePage := r.URL.Query().Get("page")
	count, offset, next := 100, 0, true
	if nativePage == "2" {
		count, offset, next = 2, 100, false
	} else if nativePage != "1" {
		t.Error(r.URL)
	}
	rows := make([]string, count)
	for i := range rows {
		rows[i] = fmt.Sprintf(`{"mal_id":%d,"title":"Episode","aired":"2025-01-02T00:00:00+00:00"}`, offset+i+1)
	}
	return 200, fmt.Sprintf(`{"pagination":{"has_next_page":%t},"data":[%s]}`, next, strings.Join(rows, ","))
}

func TestEpisodesPaginatesCachedNativePage(t *testing.T) {
	requests := 0
	client := providerhttp.New(providertest.Client(func(r *http.Request) (int, string) {
		requests++
		return episodesResponse(t, r)
	}))
	for _, want := range []struct {
		page, total, count int
		hasNext            bool
	}{
		{1, -1, catalog.PageSize, true},
		{2, -1, catalog.PageSize, true},
		{5, -1, catalog.PageSize, true},
		{6, 102, 2, false},
	} {
		result, err := Episodes(t.Context(), client, catalog.Mappings{"myanimelist/anime": "21"}, want.page)
		if err != nil || len(result.Episodes) != want.count {
			t.Fatalf("%+v %v", result, err)
		}
		first := result.Episodes[0]
		if first.Number != strconv.Itoa(1+(want.page-1)*catalog.PageSize) || first.AirDate != "2025-01-02" {
			t.Fatal(first)
		}
		if result.Total != want.total || result.HasNext != want.hasNext {
			t.Fatal(result)
		}
	}
	if requests != 2 {
		t.Fatalf("four app pages triggered %d Tenrai requests", requests)
	}
}
