package catalog

import (
	"fmt"
	"net/http"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/providerhttp"
	"github.com/adelylria/animenow/backend/providers/providertest"
)

func TestDirectoryCandidateStopsAtCompleteBoundedQuarter(t *testing.T) {
	for _, tc := range []directoryQuarterFixture{
		{"match from second page", 2, "Comet Gear", "Comet Gear 2", "comet-gear-two"},
		{"ambiguous titles across pages", 2, "Comet Gear II", "Comet Gear 2", ""},
		{"unbounded quarter", 11, "Comet Gear II", "Comet Gear 2", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, tc.assertCandidate)
		})
	}
}

type directoryQuarterFixture struct {
	name       string
	last       int
	firstName  string
	secondName string
	want       string
}

func (tc directoryQuarterFixture) assertCandidate(t *testing.T) {
	var paths []string
	client := providerhttp.New(providertest.Client(func(r *http.Request) (int, string) {
		paths = append(paths, r.URL.RequestURI())
		if r.URL.Query().Get("p") == "2" {
			return http.StatusOK, fmt.Sprintf(`<script>var animes = {"current_page":2,"last_page":2,"data":[
				{"slug":"comet-gear-two","title":%q,"type":"TV"}]};</script>`, tc.secondName)
		}
		return http.StatusOK, fmt.Sprintf(`<script>var animes = {"current_page":1,"last_page":%d,"data":[
			{"slug":"comet-gear-one","title":%q,"type":"TV"}]};</script>`, tc.last, tc.firstName)
	}))
	anime := catalog.Anime{Title: "Comet Gear II", Format: "TV"}
	got, err := directoryCandidate(t.Context(), client, anime, quarter{year: 2026, season: 3}, animeTitleKeys(anime, "2026"))
	if err != nil || got != tc.want {
		t.Errorf("directory candidate %q, %v; want %q", got, err, tc.want)
	}
	wantPaths := []string{"/directorio?fecha=2026&temporada=oto%C3%B1o"}
	if tc.last == 2 {
		wantPaths = append(wantPaths, "/directorio?fecha=2026&p=2&temporada=oto%C3%B1o")
	}
	if !slices.Equal(paths, wantPaths) {
		t.Errorf("directory paths %v, want %v", paths, wantPaths)
	}
}

func TestDirectoryQuartersIncludeAdjacentSeasonNearBoundary(t *testing.T) {
	for _, tc := range []struct {
		date string
		want []quarter
	}{
		{"2026-01-09", []quarter{{2026, 0}, {2025, 3}}},
		{"2026-02-14", []quarter{{2026, 0}}},
		{"2026-04-09", []quarter{{2026, 1}, {2026, 0}}},
		{"2026-09-13", []quarter{{2026, 2}, {2026, 3}}},
		{"2026-12-31", []quarter{{2026, 3}, {2027, 0}}},
	} {
		start, _ := time.Parse(time.DateOnly, tc.date)
		if got := directoryQuarters(start); !slices.Equal(got, tc.want) {
			t.Errorf("%s: quarters %v, want %v", tc.date, got, tc.want)
		}
	}
}

func TestDirectoryCandidateRanksTitleEvidence(t *testing.T) {
	entries := []directoryEntry{
		{Slug: "kekkon-no-hanashi", Title: "Kekkon no Hanashi", Format: "TV"},
		{Slug: "kekkon-no-hanashi-movie", Title: "Kekkon no Hanashi Movie: 365 Days", Format: "Movie"},
		{Slug: "hoshi-no-uta-special", Title: "Hoshi no Uta Special", Format: "Special"},
		{Slug: "hoshi-no-uta", Title: "Hoshi no Uta", Format: "TV"},
		{Slug: "hoshi-senshi-kurumi-chan", Title: "Hoshi Senshi Kurumi-chan", Format: "TV"},
	}
	for _, tc := range []struct {
		name  string
		anime catalog.Anime
		want  string
	}{
		{"film label omitted by the catalog", catalog.Anime{Title: "Kekkon no Hanashi: 365 Days", Format: "movie"}, "kekkon-no-hanashi-movie"},
		{"subtitle omitted by the publisher", catalog.Anime{Title: "Kekkon no Hanashi: 365 Days", Format: "TV"}, "kekkon-no-hanashi"},
		{"OVA listed as a special", catalog.Anime{Title: "Hoshi no Uta OVA", Format: "OVA"}, "hoshi-no-uta-special"},
		{"different release type", catalog.Anime{Title: "Hoshi no Uta", Format: "movie"}, ""},
		{"retranslated title", catalog.Anime{Title: "Hoshi Fighter Kurumi-chan", Format: "TV"}, "hoshi-senshi-kurumi-chan"},
		{"retranslated title of another season", catalog.Anime{Title: "Hoshi Fighter Kurumi-chan 2nd Season", Format: "TV"}, ""},
	} {
		keys := animeTitleKeys(tc.anime, "2026")
		if got := candidateFromDirectory(entries, tc.anime, keys); got != tc.want {
			t.Errorf("%s: candidate %q, want %q", tc.name, got, tc.want)
		}
	}
}
