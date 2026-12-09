package playback

import (
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/providerhttp"
	"github.com/adelylria/animenow/backend/providers/providertest"
)

const douluoSeriesPath = "/douluo-dalu-2nd-season/"
const douluoIndexPath = "/ajax/episodes/4625/"

func TestPublishedDouluoPartsShareOnlyTheirSourcePages(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		client, requests := douluoChapterClient(t, 1, 2, 3, 4, 5)
		first := catalog.Anime{ID: "42037", Title: "Douluo Dalu 2", CatalogSlug: "douluo-dalu-2",
			StartDate: "2018-12-01", Format: "ONA", Status: "finished", EpisodeCount: 52}
		hao := catalog.Anime{ID: "44607", Title: "Douluo Dalu: Hao Tian Yang Wei", CatalogSlug: "douluo-dalu-hao-tian-yang-wei",
			StartDate: "2019-11-23", Format: "ONA", Status: "finished", EpisodeCount: 13}
		qian := catalog.Anime{ID: "44609", Title: "Douluo Dalu: Qian Hua Xi Jin", CatalogSlug: "douluo-dalu-qian-hua-xi-jin",
			StartDate: "2020-02-22", Format: "ONA", Status: "finished", EpisodeCount: 13}
		assertDouluoTotal(t, client, hao, hao.EpisodeCount)
		assertDouluoPage(t, client, hao, douluoPageFixture{page: 1, pages: 1, total: hao.EpisodeCount, first: 53, last: 65, latest: 65})
		want := map[string]int{"GET " + douluoSeriesPath: 1, "POST " + douluoIndexPath + "4": 1, "POST " + douluoIndexPath + "5": 1}
		assertDouluoRequests(t, requests, want, "Hao Tian Yang Wei")
		assertDouluoTotal(t, client, qian, qian.EpisodeCount)
		assertDouluoPage(t, client, qian, douluoPageFixture{page: 1, pages: 1, total: qian.EpisodeCount, first: 66, last: 78, latest: 78})
		assertHaoChapterBoundaries(t, client, hao)
		assertDouluoRequests(t, requests, want, "Qian Hua Xi Jin and exact lookup")

		assertDouluoTotal(t, client, first, first.EpisodeCount)
		for page := 1; page <= 4; page++ {
			assertDouluoPage(t, client, first, douluoPageFixture{
				page: page, pages: 4, total: first.EpisodeCount, first: (page-1)*16 + 1, last: min(52, page*16), latest: 52,
			})
		}
		for page := 1; page <= 3; page++ {
			want["POST "+douluoIndexPath+strconv.Itoa(page)] = 1
		}
		assertDouluoRequests(t, requests, want, "Douluo Dalu 2")
	})
}

func assertHaoChapterBoundaries(t *testing.T, client *providerhttp.Client, anime catalog.Anime) {
	t.Helper()
	for _, number := range []string{"52", "53", "65", "66"} {
		got, err := Published(t.Context(), client, anime, 1, number)
		inPart := number == "53" || number == "65"
		if err != nil || got.Total != 13 || got.Latest != "65" ||
			inPart && (len(got.Episodes) != 1 || got.Episodes[0].Number != number) ||
			!inPart && len(got.Episodes) != 0 {
			t.Errorf("exact chapter %s: got %+v, %v", number, got, err)
		}
	}
}

func TestPublishedLaterDouluoPartsShareTheirBoundaryPage(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		client, requests := douluoChapterClient(t, 5, 6, 7)
		assertSmallDouluoParts(t, client, requests, []douluoPartFixture{
			{
				anime: catalog.Anime{ID: "44611", Title: "Douluo Dalu: Xiaowu Juebie", CatalogSlug: "douluo-dalu-xiaowu-juebie",
					StartDate: "2020-05-23", Format: "ONA", Status: "finished", EpisodeCount: 13},
				first: 79, last: 91, newPages: []int{5, 6},
			},
			{
				anime: catalog.Anime{ID: "44616", Title: "Douluo Dalu: Xingdou Xian Ji Pian", CatalogSlug: "douluo-dalu-xingdou-xian-ji-pian",
					StartDate: "2020-08-22", Format: "ONA", Status: "finished", EpisodeCount: 13},
				first: 92, last: 104, newPages: []int{7},
			},
		})
	})
}

func TestPublishedFinalDouluoPartsUseOnlyTheirPages(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		client, requests := douluoChapterClient(t, 12, 14, 15)
		assertSmallDouluoParts(t, client, requests, []douluoPartFixture{
			{
				anime: catalog.Anime{ID: "47595", Title: "Douluo Dalu: Senlin Shou Ying", CatalogSlug: "douluo-dalu-senlin-shou-ying",
					StartDate: "2022-12-17", Format: "ONA", Status: "finished", EpisodeCount: 3},
				first: 213, last: 215, newPages: []int{14},
			},
			{
				anime: catalog.Anime{ID: "47596", Title: "Douluo Dalu: Tianshi Jianglin", CatalogSlug: "douluo-dalu-tianshi-jianglin",
					StartDate: "2023-01-06", Format: "ONA", Status: "finished", EpisodeCount: 3},
				first: 216, last: 218,
			},
			{
				anime: catalog.Anime{ID: "47603", Title: "Douluo Dalu: Shuang Shen Zhi Zhan", CatalogSlug: "douluo-dalu-shuang-shen-zhi-zhan",
					StartDate: "2023-05-27", Format: "ONA", Status: "finished", EpisodeCount: 3},
				first: 236, last: 238, newPages: []int{15},
			},
			{
				anime: catalog.Anime{ID: "46150", Title: "Douluo Dalu: Fenghuo Buxi", CatalogSlug: "douluo-dalu-fenghuo-buxi",
					StartDate: "2022-05-21", Format: "ONA", Status: "finished", EpisodeCount: 13},
				first: 183, last: 185, newPages: []int{12},
			},
		})
	})
}

type douluoPartFixture struct {
	anime       catalog.Anime
	first, last int
	newPages    []int
}

func (p douluoPartFixture) outside() []string {
	return []string{strconv.Itoa(p.first - 1), strconv.Itoa(p.last + 1)}
}

func assertSmallDouluoParts(t *testing.T, client *providerhttp.Client, requests map[string]int, parts []douluoPartFixture) {
	t.Helper()
	for _, part := range parts {
		assertNoDouluoPlaybackOutsidePart(t, client, part)
	}
	if len(requests) != 0 {
		t.Errorf("out-of-range playback sent upstream requests: %v", requests)
	}

	want := map[string]int{"GET " + douluoSeriesPath: 1}
	for _, part := range parts {
		assertSmallDouluoIndex(t, client, part)
		for _, page := range part.newPages {
			want["POST "+douluoIndexPath+strconv.Itoa(page)] = 1
		}
		assertDouluoRequests(t, requests, want, part.anime.Title)
	}
}

func assertNoDouluoPlaybackOutsidePart(t *testing.T, client *providerhttp.Client, part douluoPartFixture) {
	t.Helper()
	ctx := t.Context()
	for _, number := range part.outside() {
		listed, err := Advertised(ctx, client, part.anime, number)
		if len(listed) != 0 || err != nil {
			t.Errorf("%s lists out-of-range episode %s: %+v, %v", part.anime.Title, number, listed, err)
		}
		if _, err := Resolve(ctx, client, part.anime, number, "fixture"); !errors.Is(err, catalog.ErrNotFound) {
			t.Errorf("%s resolves out-of-range episode %s: %v", part.anime.Title, number, err)
		}
	}
}

func assertSmallDouluoIndex(t *testing.T, client *providerhttp.Client, part douluoPartFixture) {
	t.Helper()
	count := part.last - part.first + 1
	assertDouluoTotal(t, client, part.anime, count)
	assertDouluoPage(t, client, part.anime, douluoPageFixture{
		page: 1, pages: 1, total: count, first: part.first, last: part.last, latest: part.last,
	})
	ctx := t.Context()
	latest := strconv.Itoa(part.last)
	for _, number := range []string{strconv.Itoa(part.first), latest} {
		found, err := Published(ctx, client, part.anime, 1, number)
		if err != nil || found.Total != count || found.Latest != latest || found.Page != 1 ||
			len(found.Episodes) != 1 || found.Episodes[0].Number != number {
			t.Errorf("%s: exact chapter %s is %+v, %v", part.anime.Title, number, found, err)
		}
	}
	for _, number := range part.outside() {
		missing, err := Published(ctx, client, part.anime, 1, number)
		if err != nil || missing.Total != count || missing.Latest != latest || len(missing.Episodes) != 0 {
			t.Errorf("%s: out-of-range chapter %s is %+v, %v", part.anime.Title, number, missing, err)
		}
	}
}

type douluoPageFixture struct {
	page, pages, total  int
	first, last, latest int
}

func assertDouluoTotal(t *testing.T, client *providerhttp.Client, anime catalog.Anime, count int) {
	t.Helper()
	total, err := PublishedTotal(t.Context(), client, anime)
	if err != nil || total != (SeriesTotal{Total: count, IndexKnown: true}) {
		t.Fatalf("%s: total %+v, %v; want %d published chapters", anime.Title, total, err, count)
	}
}

func assertDouluoPage(t *testing.T, client *providerhttp.Client, anime catalog.Anime, want douluoPageFixture) {
	t.Helper()
	got, err := Published(t.Context(), client, anime, want.page, "")
	if err != nil || got.Total != want.total || got.Page != want.page || got.Pages != want.pages ||
		got.Latest != strconv.Itoa(want.latest) || len(got.Episodes) != want.last-want.first+1 {
		t.Fatalf("%s: page %+v, %v; want page %d of %d and chapters %d–%d", anime.Title, got, err, want.page, want.pages, want.first, want.last)
	}
	for i, row := range got.Episodes {
		if number := strconv.Itoa(want.first + i); row.Number != number {
			t.Errorf("%s: row %d has chapter %s, want %s", anime.Title, i, row.Number, number)
		}
	}
}

func assertDouluoRequests(t *testing.T, requests, want map[string]int, stage string) {
	t.Helper()
	if !maps.Equal(requests, want) {
		t.Errorf("requests after %s: %v, want %v", stage, requests, want)
	}
}

func douluoChapterClient(t *testing.T, allowedPages ...int) (*providerhttp.Client, map[string]int) {
	t.Helper()
	release := scheduledMatch{slug: "douluo-dalu-2nd-season", title: "Douluo Dalu 2nd Season"}
	series := matchingSeriesPage(release, "4625", "01 de Diciembre de 2018", "Soul Land") +
		`<a id="uep" href="https://jkanime.net/douluo-dalu-2nd-season/238/"></a>`
	requests := map[string]int{}
	client := providerhttp.New(providertest.Client(func(r *http.Request) (int, string) {
		key := r.Method + " " + r.URL.Path
		requests[key]++
		if key == "GET "+douluoSeriesPath {
			return http.StatusOK, series
		}
		if raw, ok := strings.CutPrefix(key, "POST "+douluoIndexPath); ok {
			if page, err := strconv.Atoi(raw); err == nil && slices.Contains(allowedPages, page) {
				return http.StatusOK, douluoIndexFixture(page)
			}
		}
		t.Errorf("unexpected upstream request %s", key)
		return http.StatusNotFound, ""
	}))
	return client, requests
}

func douluoIndexFixture(page int) string {
	var rows []string
	for n := (page-1)*16 + 1; n <= min(page*16, 238); n++ {
		rows = append(rows, fmt.Sprintf(`{"id":%d,"number":%d,"title":"Douluo Dalu 2nd Season - %d"}`, 80000+n, n, n))
	}
	return fmt.Sprintf(`{"current_page":%d,"last_page":15,"per_page":16,"total":238,"data":[%s]}`,
		page, strings.Join(rows, ","))
}
