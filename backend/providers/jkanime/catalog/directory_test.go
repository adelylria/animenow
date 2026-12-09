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
	start := time.Date(2026, 11, 5, 0, 0, 0, 0, time.UTC)
	got, err := directoryCandidate(t.Context(), client, anime, start, animeTitleKeys(anime, "2026"))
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
