package kitsu

import (
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/adelylria/animenow/backend/catalog"
)

func TestListingTranslatesTheDirectoryFilters(t *testing.T) {
	recent, oldest := "-startDate,popularityRank", "startDate,popularityRank"
	premiered := "current,finished"
	since := fmt.Sprintf("%d..%d", earliestPremiere, catalog.LastYear(time.Now()))
	for _, tt := range []struct {
		name   string
		query  string
		filter catalog.Filter
		want   map[string]string
		cutOut bool
	}{
		{"latest premieres", "", catalog.Filter{}, map[string]string{"sort": recent, "filter[status]": premiered}, false},
		{"explicit latest premieres", "", catalog.Filter{Sort: catalog.SortRecent}, map[string]string{"sort": recent, "filter[status]": premiered}, false},
		{"latest premieres of a format", "", catalog.Filter{Format: "movie"}, map[string]string{"sort": recent, "filter[subtype]": "movie"}, true},
		{"one status of a format", "", catalog.Filter{Format: "tv", Status: "current"}, map[string]string{"sort": recent, "filter[subtype]": "TV", "filter[status]": "current"}, false},
		{"most popular", "", catalog.Filter{Format: "ova", Sort: catalog.SortPopular}, map[string]string{"sort": "popularityRank", "filter[subtype]": "OVA"}, false},
		{"best rated", "", catalog.Filter{Sort: catalog.SortRated}, map[string]string{"sort": "ratingRank"}, false},
		{"oldest", "", catalog.Filter{Sort: catalog.SortOldest}, map[string]string{"sort": oldest, "filter[year]": since}, false},
		{"oldest of a year", "", catalog.Filter{Sort: catalog.SortOldest, Year: 1990}, map[string]string{"sort": oldest, "filter[year]": "1990"}, false},
		{"genre and demographic", "", catalog.Filter{Genre: "action", Demographic: "shounen", Status: "upcoming"},
			map[string]string{"sort": recent, "filter[categories]": "action,shounen", "filter[status]": "upcoming"}, false},
		{"demographic alone", "", catalog.Filter{Demographic: "josei", Status: "finished"},
			map[string]string{"sort": recent, "filter[categories]": "josei", "filter[status]": "finished"}, false},
		{"season of a year", "", catalog.Filter{Season: "winter", Year: 2027, Status: "upcoming"},
			map[string]string{"sort": recent, "filter[season]": "winter", "filter[seasonYear]": "2027", "filter[status]": "upcoming"}, false},
		{"season of every year", "", catalog.Filter{Season: "fall", Sort: catalog.SortOldest},
			map[string]string{"sort": oldest, "filter[season]": "fall", "filter[year]": since}, false},
		{"search", "  Dragon   BALL ", catalog.Filter{Format: "movie"}, map[string]string{"filter[text]": "dragon ball", "filter[subtype]": "movie"}, false},
		{"newest matches of a search", "dragon", catalog.Filter{Sort: catalog.SortRecent},
			map[string]string{"filter[text]": "dragon", "sort": recent}, false},
		{"newest matches of a search and format", "dragon", catalog.Filter{Format: "tv", Sort: catalog.SortRecent},
			map[string]string{"filter[text]": "dragon", "sort": recent, "filter[subtype]": "TV"}, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			params, cutOut := listing(tt.query, tt.filter)
			if params.Get("fields[anime]") != animeFields {
				t.Errorf("fields = %q", params.Get("fields[anime]"))
			}
			params.Del("fields[anime]")
			got := make(map[string]string, len(params))
			for key := range params {
				got[key] = params.Get(key)
			}
			if !reflect.DeepEqual(got, tt.want) || cutOut != tt.cutOut {
				t.Errorf("listing = %v, cut out %v; want %v, %v", got, cutOut, tt.want, tt.cutOut)
			}
		})
	}
}

// fakeListing answers like Kitsu for the action movies in newest-first
// order: every position has a status, and each count reports how many
// positions have that status unless counts says otherwise.
type fakeListing struct {
	t        *testing.T
	statuses []string
	counts   map[string]int
	fail     string // A status whose count fails.
	mu       sync.Mutex
	requests []string
}

func (f *fakeListing) serve(r *http.Request) (*http.Response, error) {
	q := r.URL.Query()
	if q.Get("filter[subtype]") != "movie" || q.Get("filter[categories]") != "action" {
		f.t.Errorf("a request lost the filters: %v", q)
	}
	if status := q.Get("filter[status]"); status != "" {
		f.log("count " + status)
		if q.Get("page[limit]") != "1" || q.Has("sort") || q.Has("page[offset]") {
			f.t.Errorf("unexpected count request: %v", q)
		}
		if status == f.fail {
			return httpResult(http.StatusServiceUnavailable, ""), nil
		}
		return httpResult(200, fmt.Sprintf(`{"data":[],"meta":{"count":%d}}`, f.count(status))), nil
	}
	offset, _ := strconv.Atoi(q.Get("page[offset]"))
	f.log("page " + strconv.Itoa(offset))
	if q.Get("page[limit]") != "20" || offset%20 != 0 || q.Get("sort") != "-startDate,popularityRank" {
		f.t.Errorf("pages must be whole and in date order: %v", q)
	}
	rows := make([]string, 0, 20)
	for at := offset; at < min(offset+20, len(f.statuses)); at++ {
		rows = append(rows, fmt.Sprintf(`{"id":"%d","attributes":{"status":%q}}`, at+1, f.statuses[at]))
	}
	return httpResult(200, `{"data":[`+strings.Join(rows, ",")+`],"meta":{"count":`+strconv.Itoa(len(f.statuses))+`}}`), nil
}

func (f *fakeListing) log(request string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.requests = append(f.requests, request)
}

func (f *fakeListing) logged() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Sorted(slices.Values(f.requests))
}

func (f *fakeListing) count(status string) int {
	if n, ok := f.counts[status]; ok {
		return n
	}
	n := 0
	for _, s := range f.statuses {
		if s == status {
			n++
		}
	}
	return n
}

// movieListing has three upcoming and two unreleased titles ahead of 34
// premiered ones, every third still airing, and then two undated titles.
func movieListing() []string {
	statuses := []string{"upcoming", "upcoming", "unreleased", "upcoming", "unreleased"}
	for i := range 34 {
		status := "finished"
		if i%3 == 2 {
			status = "current"
		}
		statuses = append(statuses, status)
	}
	return append(statuses, "tba", "tba")
}

func ids(entries []catalog.Anime) []int {
	out := make([]int, len(entries))
	for i, entry := range entries {
		out[i], _ = strconv.Atoi(entry.ID)
	}
	return out
}

func span(from, to int) []int {
	out := make([]int, 0, to-from)
	for id := from; id < to; id++ {
		out = append(out, id)
	}
	return out
}

var actionMovies = catalog.Filter{Format: "movie", Genre: "action"}

// wantPage fails unless a page of movieListing's 34 premiered titles lists
// those with identifiers from first up to, but not including, end.
func wantPage(t *testing.T, name string, page catalog.CatalogPage, err error, first, end int, next bool) {
	t.Helper()
	if err != nil || page.Entries == nil || !reflect.DeepEqual(ids(page.Entries), span(first, end)) || page.Total != 34 || page.HasNext != next {
		t.Fatalf("%s = %v, total %d, next %v (%v)", name, ids(page.Entries), page.Total, page.HasNext, err)
	}
}

func TestFormatPremieresSkipTheAnnouncedTitlesAheadOfThem(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		kitsu := &fakeListing{t: t, statuses: movieListing()}
		s := withTransport(kitsu.serve)
		first, err := s.Catalog(t.Context(), "", actionMovies, 1)
		wantPage(t, "first page", first, err, 6, 26, true)
		wantRequests := []string{"count current", "count finished", "count unreleased", "count upcoming", "page 0", "page 20"}
		if got := kitsu.logged(); !reflect.DeepEqual(got, wantRequests) {
			t.Fatalf("first page requests = %v, want %v", got, wantRequests)
		}
		second, err := s.Catalog(t.Context(), "", actionMovies, 2)
		wantPage(t, "second page", second, err, 26, 40, false)
		past, err := s.Catalog(t.Context(), "", actionMovies, 3)
		wantPage(t, "page past the end", past, err, 40, 40, false)
		if got := kitsu.logged(); !reflect.DeepEqual(got, wantRequests) {
			t.Fatalf("later pages should reuse the counts and pages: %v", got)
		}
		if detail, err := s.Anime(t.Context(), "26"); err != nil || detail.Status != "current" {
			t.Fatalf("a listed title should open from the listing: %+v (%v)", detail, err)
		}
	})
}

func TestFormatPremieresDropTitlesWhoseStatusChangedSinceTheCount(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		statuses := movieListing()
		statuses[5] = "upcoming" // It was counted as premiered moments ago.
		kitsu := &fakeListing{t: t, statuses: statuses, counts: map[string]int{"upcoming": 3, "finished": 23}}
		page, err := withTransport(kitsu.serve).Catalog(t.Context(), "", actionMovies, 1)
		wantPage(t, "page", page, err, 7, 26, true)
	})
}

func TestFormatPremieresReportKitsuFailures(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		kitsu := &fakeListing{t: t, statuses: movieListing(), fail: "unreleased"}
		if _, err := withTransport(kitsu.serve).Catalog(t.Context(), "", actionMovies, 1); !errors.Is(err, catalog.ErrUnavailable) {
			t.Fatalf("a failed count = %v", err)
		}
		if got := kitsu.logged(); slices.ContainsFunc(got, func(request string) bool { return strings.HasPrefix(request, "page") }) {
			t.Fatalf("a failed count should not read pages: %v", got)
		}
		one := &fakeListing{t: t, statuses: []string{"finished"}}
		for name, page := range map[string]string{
			"an invalid identifier": `{"data":[{"id":"x","attributes":{"status":"finished"}}],"meta":{"count":1}}`,
			"a page without data":   `{"meta":{"count":1}}`,
		} {
			s := withTransport(func(r *http.Request) (*http.Response, error) {
				if r.URL.Query().Has("filter[status]") {
					return one.serve(r)
				}
				return httpResult(200, page), nil
			})
			if _, err := s.Catalog(t.Context(), "", actionMovies, 1); !errors.Is(err, catalog.ErrUnavailable) {
				t.Errorf("%s = %v", name, err)
			}
		}
		countless := withTransport(func(*http.Request) (*http.Response, error) {
			return httpResult(200, `{"meta":{"count":3}}`), nil
		})
		if _, err := countless.Catalog(t.Context(), "", actionMovies, 1); !errors.Is(err, catalog.ErrUnavailable) {
			t.Fatalf("a count without data = %v", err)
		}
	})
}

func TestCatalogPageRejectsInvalidIdentifiers(t *testing.T) {
	s := withTransport(func(*http.Request) (*http.Response, error) {
		return httpResult(200, `{"data":[{"id":"01","attributes":{}}],"meta":{"count":1}}`), nil
	})
	if _, err := s.Catalog(t.Context(), "", catalog.Filter{Sort: catalog.SortPopular}, 1); !errors.Is(err, catalog.ErrUnavailable) {
		t.Fatalf("an invalid identifier = %v", err)
	}
}
