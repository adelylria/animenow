package episodeindex

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/providerhttp"
	"github.com/adelylria/animenow/backend/providers/providertest"
)

// officialListing publishes chapters 1..count, newest first like the broadcaster.
func officialListing(count int) string {
	items := make([]string, 0, count)
	for n := count; n > 0; n-- {
		items = append(items, fmt.Sprintf(`{"id":%d,"capitol":%d,"nom_friendly":"capitol-%d","titol":"T1xC%d - Capítol %d",
			"tipus_contingut":"PPD","data_publicacio":"01/01/2020 08:00:00","data_caducitat":null,
			"programes":{"programa":[{"id":"75816"}]},"puidioma":[{"id":"PU_CATALA","main":true}]}`, 6397000+n, n, n, n, n))
	}
	return `{"resposta":{"status":"OK","items":{"item":[` + strings.Join(items, ",") +
		fmt.Sprintf(`]},"paginacio":{"total_items":%d}}}`, count)
}

func TestNextFollowsTheIndexAcrossPages(t *testing.T) {
	const id = "3cat:75816"
	requests := 0
	client := providerhttp.New(providertest.Client(func(r *http.Request) (int, string) {
		requests++
		return http.StatusOK, officialListing(20)
	}))
	s := New(client, nil)
	for after, want := range map[string]string{"": "1", "3": "4", "16": "17", "19": "20", "20": "", "25": "", "0": "1"} {
		next, err := s.Next(t.Context(), id, after)
		got := ""
		if next.Episode != nil {
			got = next.Episode.Number
		}
		if err != nil || got != want || next.Latest != "20" {
			t.Errorf("Next(%q) = %+v (%v), want episode %q", after, next, err, want)
		}
	}
	if requests != 1 {
		t.Errorf("the index was requested %d times, want once", requests)
	}
	if _, err := s.Next(t.Context(), id, "01"); err != catalog.ErrInvalidInput {
		t.Errorf("Next with an invalid episode = %v", err)
	}
}

func TestNextOfAnEmptyIndexHasNoEpisode(t *testing.T) {
	client := providerhttp.New(providertest.Client(func(*http.Request) (int, string) {
		return http.StatusOK, officialListing(0)
	}))
	for _, after := range []string{"", "1"} {
		next, err := New(client, nil).Next(t.Context(), "3cat:75816", after)
		if err != nil || next.Episode != nil || next.Latest != "" {
			t.Errorf("Next(%q) of an empty index = %+v (%v)", after, next, err)
		}
	}
}

func TestOfficialIndexOffersExactSearchUsingThePublishedListing(t *testing.T) {
	const id = "3cat:75816"
	requests := 0
	client := providerhttp.New(providertest.Client(func(r *http.Request) (int, string) {
		requests++
		if r.URL.Host != "api.3cat.cat" || r.URL.Path != "/videos" || r.URL.Query().Get("programatv_id") != "75816" {
			t.Errorf("unexpected index request %s", r.URL)
		}
		return http.StatusOK, `{"resposta":{"status":"OK","items":{"item":[
			{"id":6397190,"capitol":2,"nom_friendly":"el-malson","titol":"T1xC2 - El malson",
			 "tipus_contingut":"PPD","data_publicacio":"01/01/2020 08:00:00","data_caducitat":null,
			 "programes":{"programa":[{"id":"75816"}]},"puidioma":[{"id":"PU_CATALA","main":true}]},
			{"id":6397189,"capitol":1,"nom_friendly":"la-princesa-i-sant-jordi","titol":"T1xC1 - La princesa i Sant Jordi",
			 "tipus_contingut":"PPD","data_publicacio":"01/01/2020 08:00:00","data_caducitat":null,
			 "programes":{"programa":[{"id":"75816"}]},"puidioma":[{"id":"PU_CATALA","main":true}]}
		]},"paginacio":{"total_items":2}}}`
	}))
	s := New(client, nil)
	first, err := s.Page(t.Context(), id, 1, "")
	if err != nil || first.PublisherID != id || first.Latest != "2" || first.Pages != 1 ||
		first.Total != 2 || len(first.Episodes) != 2 || first.Episodes[0].Number != "1" {
		t.Fatalf("first page = %+v, error = %v", first, err)
	}
	selected, err := s.Page(t.Context(), id, 1, "2")
	if err != nil || selected.Page != 1 || len(selected.Episodes) != 1 || selected.Episodes[0].Title != "El malson" {
		t.Fatalf("searched page = %+v, error = %v", selected, err)
	}
	missing, err := s.Page(t.Context(), id, 1, "3")
	if err != nil || missing.Page != 0 || missing.Total != 2 || len(missing.Episodes) != 0 || requests != 1 {
		t.Fatalf("missing episode = %+v, requests = %d, error = %v", missing, requests, err)
	}
}
