package api

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/synctest"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/episodeindex"
	"github.com/adelylria/animenow/backend/playback"
	jkplayback "github.com/adelylria/animenow/backend/providers/jkanime/playback"
	"github.com/adelylria/animenow/backend/providers/providertest"
)

func TestCatalogPublishedUsesOnlyFirstIndexAndItsCache(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var mu sync.Mutex
		calls := make(map[string]int)
		client := providertest.Client(func(r *http.Request) (int, string) {
			path := r.URL.Host + r.URL.Path
			mu.Lock()
			calls[path]++
			mu.Unlock()
			return publishedFixture(t, path)
		})
		handler := testAPIMux(client, nil)
		foundAndMissing := map[string]episodeindex.Count{
			"12": {Count: 26, Status: episodeindex.Complete},
			"18": {Status: episodeindex.Complete},
		}
		for _, tc := range []struct {
			ids  string
			want map[string]episodeindex.Count
		}{
			{"12,18", foundAndMissing},
			{"18,12", foundAndMissing},
			{"27,29", map[string]episodeindex.Count{
				"27": {Status: episodeindex.Complete},
				"29": {Status: episodeindex.Unknown},
			}},
		} {
			res := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "/api/catalog/published?ids="+tc.ids, nil)
			handler.ServeHTTP(res, req)
			var rows map[string]episodeindex.Count
			if err := json.Unmarshal(res.Body.Bytes(), &rows); res.Code != http.StatusOK || err != nil || !maps.Equal(rows, tc.want) {
				t.Fatalf("published batch %s returned %d %s", tc.ids, res.Code, res.Body)
			}
		}
		expected := map[string]int{
			"kitsu.app/api/edge/anime/12":    1,
			"kitsu.app/api/edge/anime/18":    1,
			"jkanime.net/example/":           1,
			"jkanime.net/ajax/episodes/42/1": 1,
			"jkanime.net/missing/":           1,
			"kitsu.app/api/edge/anime/27":    1,
			"jkanime.net/empty/":             1,
			"jkanime.net/ajax/episodes/43/1": 1,
			"kitsu.app/api/edge/anime/29":    1,
			"jkanime.net/incomplete/":        1,
			"jkanime.net/ajax/episodes/44/1": 1,
		}
		mu.Lock()
		defer mu.Unlock()
		if !maps.Equal(calls, expected) {
			t.Errorf("unexpected upstream traffic: %v", calls)
		}
	})
}

func publishedFixture(t *testing.T, path string) (int, string) {
	t.Helper()
	switch path {
	case "kitsu.app/api/edge/anime/12":
		return 200, `{"data":{"id":"12","attributes":{"canonicalTitle":"Example","startDate":"2017-10-03","subtype":"TV"}}}`
	case "kitsu.app/api/edge/anime/18":
		return 200, `{"data":{"id":"18","attributes":{"canonicalTitle":"Missing","startDate":"2017-10-03","subtype":"movie"}}}`
	case "kitsu.app/api/edge/anime/27":
		return 200, `{"data":{"id":"27","attributes":{"canonicalTitle":"Empty","startDate":"2017-10-03","subtype":"TV"}}}`
	case "kitsu.app/api/edge/anime/29":
		return 200, `{"data":{"id":"29","attributes":{"canonicalTitle":"Incomplete","startDate":"2017-10-03","subtype":"TV"}}}`
	case "jkanime.net/example/":
		return 200, `<div class="anime_info"><h3>Example</h3></div><li rel="tipo">Tipo: Serie</li>
<li>Emitido: 03 de Octubre de 2017</li><meta name="csrf-token" content="public-form">
<script>const url='https://jkanime.net/ajax/episodes/42/'</script>`
	case "jkanime.net/empty/":
		return 200, `<div class="anime_info"><h3>Empty</h3></div><li rel="tipo">Tipo: Serie</li>
<li>Emitido: 03 de Octubre de 2017</li><meta name="csrf-token" content="public-form">
<script>const url='https://jkanime.net/ajax/episodes/43/'</script>`
	case "jkanime.net/incomplete/":
		return 200, `<div class="anime_info"><h3>Incomplete</h3></div><li rel="tipo">Tipo: Serie</li>
<li>Emitido: 03 de Octubre de 2017</li><meta name="csrf-token" content="public-form">
<script>const url='https://jkanime.net/ajax/episodes/44/'</script>`
	case "jkanime.net/ajax/episodes/42/1":
		return 200, `{"current_page":1,"last_page":2,"per_page":16,"total":26,"data":[{"id":1,"number":1}]}`
	case "jkanime.net/ajax/episodes/43/1":
		return 200, `{"current_page":1,"last_page":1,"per_page":16,"total":0,"data":[]}`
	case "jkanime.net/ajax/episodes/44/1":
		return 200, `{"current_page":1,"last_page":1,"per_page":16,"data":[]}`
	case "jkanime.net/missing/":
		return 404, ""
	default:
		t.Errorf("unexpected upstream request: %s", path)
		return 404, ""
	}
}

// finishedSeriesFixtures lists two finished series that JKAnime files under
// other slugs, found through its directory.
func finishedSeriesFixtures() map[string]string {
	return map[string]string{
		"GET api.3cat.cat/v2/programestv/75816/": "",
		"GET kitsu.app/api/edge/anime": `{"data":[
			{"id":"51","attributes":{"canonicalTitle":"The Ashen Gear","titles":{"en_jp":"Hai no Haguruma"},
				"startDate":"2024-04-04","subtype":"TV","status":"finished"}},
			{"id":"52","attributes":{"canonicalTitle":"A Clock by the Sea","titles":{"en_jp":"Shiosai Dokei"},
				"startDate":"2024-05-04","subtype":"TV","status":"finished"}}
			],"meta":{"count":2}}`,
		"GET jkanime.net/the-ashen-gear/":     "",
		"GET jkanime.net/a-clock-by-the-sea/": "",
		"GET jkanime.net/directorio?fecha=2024&temporada=primavera": `<script>
			var animes = {"current_page":1,"last_page":1,"data":[
				{"slug":"hai-no-haguruma-2024","title":"Hai no Haguruma","type":"TV","status":"finished"},
				{"slug":"shiosai-dokei-tv","title":"Shiosai Dokei","type":"TV","status":"finished"}
			]};
		</script>`,
		"GET jkanime.net/hai-no-haguruma-2024/": `<meta property="og:url" content="https://jkanime.net/hai-no-haguruma-2024/">
			<div class="anime_info"><h3>Hai no Haguruma</h3><span>The Ashen Gear</span></div>
			<li rel="tipo">Tipo: Serie</li><li>Emitido: 04 de Abril de 2024</li>
			<meta name="csrf-token" content="public-form">
			<a id="uep" href="https://jkanime.net/hai-no-haguruma-2024/26/"></a>
			<script>const url='https://jkanime.net/ajax/episodes/91/'</script>`,
		"GET jkanime.net/shiosai-dokei-tv/": `<meta property="og:url" content="https://jkanime.net/shiosai-dokei-tv/">
			<div class="anime_info"><h3>Shiosai Dokei</h3><span>A Clock by the Sea</span></div>
			<li rel="tipo">Tipo: Serie</li><li>Emitido: 04 de Mayo de 2024</li>
			<meta name="csrf-token" content="public-form">
			<script>const url='https://jkanime.net/ajax/episodes/92/'</script>`,
		"POST jkanime.net/ajax/episodes/91/1": `{"current_page":1,"last_page":2,"per_page":16,"total":26,"data":[
			{"id":101,"number":1},{"id":102,"number":2},{"id":103,"number":3},{"id":104,"number":4},
			{"id":105,"number":5},{"id":106,"number":6},{"id":107,"number":7},{"id":108,"number":8},
			{"id":109,"number":9},{"id":110,"number":10},{"id":111,"number":11},{"id":112,"number":12},
			{"id":113,"number":13},{"id":114,"number":14},{"id":115,"number":15},{"id":116,"number":16}
		]}`,
		"POST jkanime.net/ajax/episodes/92/1": `{"current_page":1,"last_page":1,"per_page":16,"total":2,
			"data":[{"id":201,"number":1},{"id":202,"number":2}]}`,
	}
}

var finishedSeriesCounts = map[string]episodeindex.Count{
	"51": {Count: 26, Status: episodeindex.Complete},
	"52": {Count: 2, Status: episodeindex.Complete},
}

func TestCatalogPublishedAndDetailShareFinishedSeriesDirectory(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		handler, assertTraffic := publishedTestHandler(t, finishedSeriesFixtures())
		var page catalogListing
		readPublishedTestJSON(t, handler, "/api/catalog", &page)
		if len(page.Entries) != 2 || page.Published != nil {
			t.Fatalf("finished entries: %+v", page)
		}
		for _, ids := range []string{"51,52", "52,51"} {
			var rows map[string]episodeindex.Count
			readPublishedTestJSON(t, handler, "/api/catalog/published?ids="+ids, &rows)
			if !maps.Equal(rows, finishedSeriesCounts) {
				t.Fatalf("published badges: %+v, want %+v", rows, finishedSeriesCounts)
			}
			for id, badge := range finishedSeriesCounts {
				assertFirstPublishedIndex(t, handler, id, badge.Count)
			}
		}
		readPublishedTestJSON(t, handler, "/api/catalog", &page)
		if !maps.Equal(page.Published, finishedSeriesCounts) {
			t.Errorf("the listing carries %+v, want %+v", page.Published, finishedSeriesCounts)
		}
		assertTraffic()
	})
}

func TestCatalogListsTheCountsKeptFromTheLastSession(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		client, calls := fixtureClient(t, finishedSeriesFixtures())
		dir := filepath.Join(t.TempDir(), "animenow")
		first := New(client)
		page, rows := readListingAndCounts(t, first)
		if page.Published != nil || !maps.Equal(rows, finishedSeriesCounts) {
			t.Fatalf("the first session lists %+v and counts %+v", page.Published, rows)
		}
		if err := first.SaveCaches(dir); err != nil {
			t.Fatal(err)
		}
		asked := publisherCalls(calls())

		next := New(client)
		next.RestoreCaches(dir)
		page, rows = readListingAndCounts(t, next)
		if !maps.Equal(page.Published, finishedSeriesCounts) || !maps.Equal(rows, finishedSeriesCounts) {
			t.Errorf("the next session lists %+v and counts %+v", page.Published, rows)
		}
		if publisherCalls(calls()) != asked {
			t.Errorf("the next session asked JKAnime again for counts it kept")
		}
	})
}

// readListingAndCounts reads the directory and then its counts, as the app does.
func readListingAndCounts(t *testing.T, routes *Routes) (page catalogListing, rows map[string]episodeindex.Count) {
	t.Helper()
	mux := routesMux(routes, nil)
	readPublishedTestJSON(t, mux, "/api/catalog", &page)
	readPublishedTestJSON(t, mux, "/api/catalog/published?ids=51,52", &rows)
	return page, rows
}

// publisherCalls counts the requests made to JKAnime.
func publisherCalls(calls map[string]int) int {
	total := 0
	for path, n := range calls {
		if strings.Contains(path, " jkanime.net/") {
			total += n
		}
	}
	return total
}

func assertFirstPublishedIndex(t *testing.T, handler http.Handler, id string, count int) {
	t.Helper()
	var index jkplayback.IndexPage
	readPublishedTestJSON(t, handler, "/api/anime/"+id+"/episode-index", &index)
	if index.Total != count || index.Page != 1 || len(index.Episodes) != min(index.Total, 16) ||
		index.Episodes[0].Number != "1" {
		t.Errorf("index %s: %+v", id, index)
	}
}

func TestCatalogPublishedKeepsLinkClickPartsSeparate(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fixtures := map[string]string{
			"GET kitsu.app/api/edge/anime": `{"data":[
				{"id":"49889","attributes":{"canonicalTitle":"Shiguang Dailiren III Part 1",
					"titles":{"en":"Link Click Season 3 Part 1"},"slug":"shiguang-dailiren-iii","episodeCount":12,
					"startDate":"2026-08-14","subtype":"ONA","status":"finished"}},
				{"id":"51211","attributes":{"canonicalTitle":"Shiguang Dailiren III Part Two",
					"abbreviatedTitles":["Link Click III Part Two"],"slug":"shiguang-dailiren-iii-part-two",
					"startDate":null,"subtype":"ONA","status":"tba"}}
				],"meta":{"count":2}}`,
			"GET jkanime.net/shiguang-dailiren-iii/": `<meta property="og:url" content="https://jkanime.net/shiguang-dailiren-iii/">
				<div class="anime_info"><h3>Shiguang Dailiren III</h3><span>Link Click Season 3</span></div>
				<li rel="tipo">Tipo: ONA</li><li>Emitido: Viernes, 14 de Agosto de 2026</li><li>Episodios: 12</li>
				<meta name="csrf-token" content="public-form">
				<a id="uep" href="https://jkanime.net/shiguang-dailiren-iii/16/"></a>
				<script>const url='https://jkanime.net/ajax/episodes/4909/'</script>`,
			"POST jkanime.net/ajax/episodes/4909/1": `{"current_page":1,"last_page":2,"per_page":16,"total":17,"data":[
				{"id":101,"number":1},{"id":102,"number":2},{"id":103,"number":3},{"id":113,"number":3},
				{"id":104,"number":4},{"id":105,"number":5},{"id":106,"number":6},{"id":107,"number":7},
				{"id":108,"number":8},{"id":109,"number":9},{"id":110,"number":10},{"id":111,"number":11},
				{"id":112,"number":12},{"id":114,"number":13},{"id":115,"number":14},{"id":116,"number":15}
			]}`,
		}
		handler, assertTraffic := publishedTestHandler(t, fixtures)
		var catalogue catalog.CatalogPage
		readPublishedTestJSON(t, handler, "/api/catalog?q=Shiguang+Dailiren+III", &catalogue)
		if len(catalogue.Entries) != 2 {
			t.Fatalf("expected both parts in the catalogue, got %+v", catalogue)
		}
		var counts map[string]episodeindex.Count
		readPublishedTestJSON(t, handler, "/api/catalog/published?ids=49889,51211", &counts)
		expected := map[string]episodeindex.Count{
			"49889": {Count: 12, Status: episodeindex.Complete},
			"51211": {Status: episodeindex.Complete},
		}
		if !maps.Equal(counts, expected) {
			t.Fatalf("published badges: %+v, want %+v", counts, expected)
		}

		const firstPart = "/api/anime/49889/episode-index"
		var first jkplayback.IndexPage
		readPublishedTestJSON(t, handler, firstPart, &first)
		if first.Total != 12 || first.Latest != "12" || len(first.Episodes) != 12 || first.Pages != 1 {
			t.Fatalf("part 1: %+v", first)
		}
		assertPublishedChapterNumbers(t, "49889", first.Episodes, 1)
		var outside jkplayback.IndexPage
		readPublishedTestJSON(t, handler, firstPart+"?number=13", &outside)
		if outside.Total != 12 || len(outside.Episodes) != 0 {
			t.Errorf("out-of-range lookup: %+v", outside)
		}
		var second jkplayback.IndexPage
		readPublishedTestJSON(t, handler, "/api/anime/51211/episode-index", &second)
		if second.Total != 0 || second.Latest != "" || len(second.Episodes) != 0 {
			t.Errorf("part 2: %+v", second)
		}
		assertTraffic()
	})
}

func TestCatalogPublishedScopesEachSeiranPart(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const slug = "ginga-eiyuu-densetsu-die-neue-these-seiran-1"
		fixtures := map[string]string{
			"GET kitsu.app/api/edge/anime": `{"data":[
				{"id":"13825","attributes":{"canonicalTitle":"Ginga Eiyuu Densetsu: Die Neue These Seiran 1",
					"titles":{"en":"The Legend of the Galactic Heroes The New Thesis Stellar War Part 1"},
					"slug":"ginga-eiyuu-densetsu-die-neue-these-seiran","episodeCount":4,
					"startDate":"2019-09-27","subtype":"movie","status":"finished"}},
				{"id":"42352","attributes":{"canonicalTitle":"Ginga Eiyuu Densetsu: Die Neue These Seiran 2",
					"titles":{"en":"The Legend of the Galactic Heroes The New Thesis Stellar War Part 2"},
					"slug":"ginga-eiyuu-densetsu-die-neue-these-seiran-two","episodeCount":4,
					"startDate":"2019-10-25","subtype":"movie","status":"finished"}},
				{"id":"42353","attributes":{"canonicalTitle":"Ginga Eiyuu Densetsu: Die Neue These Seiran 3",
					"titles":{"en":"The Legend of the Galactic Heroes The New Thesis Stellar War Part 3"},
					"slug":"ginga-eiyuu-densetsu-die-neue-these-seiran-three","episodeCount":4,
					"startDate":"2019-11-29","subtype":"movie","status":"finished"}}
				],"meta":{"count":3}}`,
			"GET jkanime.net/" + slug + "/": `<meta property="og:url" content="https://jkanime.net/` + slug + `/">
				<div class="anime_info"><h3>Ginga Eiyuu Densetsu: Die Neue These - Seiran 1</h3></div>
				<li rel="tipo">Tipo: Serie</li><li>Emitido: Viernes, 27 de Septiembre de 2019</li>
				<li>Episodios: 12</li><meta name="csrf-token" content="public-form">
				<a id="uep" href="https://jkanime.net/` + slug + `/12/"></a>
				<script>const url='https://jkanime.net/ajax/episodes/2545/'</script>`,
			"POST jkanime.net/ajax/episodes/2545/1": `{"current_page":1,"last_page":1,"per_page":16,"total":12,"data":[
				{"id":101,"number":1},{"id":102,"number":2},{"id":103,"number":3},{"id":104,"number":4},
				{"id":105,"number":5},{"id":106,"number":6},{"id":107,"number":7},{"id":108,"number":8},
				{"id":109,"number":9},{"id":110,"number":10},{"id":111,"number":11},{"id":112,"number":12}
			]}`,
		}
		handler, assertTraffic := publishedTestHandler(t, fixtures)
		var catalogue catalog.CatalogPage
		readPublishedTestJSON(t, handler, "/api/catalog?q=Ginga+Eiyuu+Densetsu+Die+Neue+These+Seiran", &catalogue)
		if len(catalogue.Entries) != 3 {
			t.Fatalf("expected all three Kitsu entries, got %+v", catalogue)
		}
		var counts map[string]episodeindex.Count
		readPublishedTestJSON(t, handler, "/api/catalog/published?ids=13825,42352", &counts)
		readPublishedTestJSON(t, handler, "/api/catalog/published?ids=42353", &counts)
		for _, part := range []seiranPart{
			{"13825", 1, 4, []string{"5"}},
			{"42352", 5, 8, []string{"4", "9"}},
			{"42353", 9, 12, []string{"8", "13"}},
		} {
			assertSeiranPart(t, handler, part, counts[part.id])
		}
		var full jkplayback.IndexPage
		readPublishedTestJSON(t, handler, "/api/anime/jk:"+slug+"/episode-index", &full)
		if full.Total != 12 || len(full.Episodes) != 12 || full.Latest != "12" || full.PublisherID != "2545" {
			t.Errorf("unscoped publisher index: %+v", full)
		}
		assertTraffic()
	})
}

type seiranPart struct {
	id          string
	first, last int
	outside     []string
}

func assertSeiranPart(t *testing.T, handler http.Handler, part seiranPart, count episodeindex.Count) {
	t.Helper()
	if want := (episodeindex.Count{Count: 4, Status: episodeindex.Complete}); count != want {
		t.Errorf("badge %s: %+v, want %+v", part.id, count, want)
	}
	base := "/api/anime/" + part.id
	last := strconv.Itoa(part.last)
	var page jkplayback.IndexPage
	readPublishedTestJSON(t, handler, base+"/episode-index", &page)
	if page.Total != 4 || len(page.Episodes) != 4 || page.Latest != last || page.Page != 1 || page.Pages != 1 || page.PublisherID != "2545" {
		t.Errorf("index %s: %+v", part.id, page)
	}
	assertPublishedChapterNumbers(t, part.id, page.Episodes, part.first)
	var exact jkplayback.IndexPage
	readPublishedTestJSON(t, handler, base+"/episode-index?number="+last, &exact)
	if exact.Page != 1 || exact.Total != 4 || len(exact.Episodes) != 1 || exact.Episodes[0].Number != last {
		t.Errorf("exact match %s/%s: %+v", part.id, last, exact)
	}
	for _, number := range part.outside {
		assertSeiranOutsideEpisode(t, handler, part.id, number, last)
	}
}

func assertSeiranOutsideEpisode(t *testing.T, handler http.Handler, id, number, last string) {
	t.Helper()
	base := "/api/anime/" + id
	var outside jkplayback.IndexPage
	readPublishedTestJSON(t, handler, base+"/episode-index?number="+number, &outside)
	if outside.Total != 4 || outside.Latest != last || len(outside.Episodes) != 0 {
		t.Errorf("out-of-range search %s/%s: %+v", id, number, outside)
	}
	var sources playback.Page
	readPublishedTestJSON(t, handler, base+"/playback/list?provider=jkanime&episode="+number, &sources)
	if len(sources.Editions) != 0 || sources.Partial {
		t.Errorf("out-of-range sources %s/%s: %+v", id, number, sources)
	}
	var playbackCopy playback.Result
	readPublishedTestJSON(t, handler, base+"/playback?provider=jkanime&episode="+number+"&edition=unknown", &playbackCopy)
	if len(playbackCopy.Editions) != 0 || len(playbackCopy.Unavailable) != 0 {
		t.Errorf("out-of-range playback resolution %s/%s: %+v", id, number, playbackCopy)
	}
}

func assertPublishedChapterNumbers(t *testing.T, id string, chapters []jkplayback.Chapter, first int) {
	t.Helper()
	for i, chapter := range chapters {
		if want := strconv.Itoa(first + i); chapter.Number != want {
			t.Errorf("chapter %s[%d]: %q, want %q", id, i, chapter.Number, want)
		}
	}
}

func publishedTestHandler(t *testing.T, fixtures map[string]string) (http.Handler, func()) {
	t.Helper()
	client, calls := fixtureClient(t, fixtures)
	return testAPIMux(client, nil), func() {
		t.Helper()
		made := calls()
		for path := range fixtures {
			if made[path] != 1 {
				t.Errorf("upstream request %s made %d times, want one", path, made[path])
			}
		}
	}
}

// fixtureClient answers upstream requests from fixtures keyed by method, host
// and path, where an empty body is a 404. calls reports the requests so far.
func fixtureClient(t *testing.T, fixtures map[string]string) (client *http.Client, calls func() map[string]int) {
	t.Helper()
	var mu sync.Mutex
	made := make(map[string]int)
	client = providertest.Client(func(r *http.Request) (int, string) {
		path := r.Method + " " + r.URL.Host + r.URL.Path
		if r.URL.Path == "/directorio" {
			path += "?" + r.URL.Query().Encode()
		}
		mu.Lock()
		made[path]++
		mu.Unlock()
		body, ok := fixtures[path]
		if !ok {
			t.Errorf("unexpected upstream request: %s", path)
		}
		if body == "" {
			return http.StatusNotFound, ""
		}
		return http.StatusOK, body
	})
	return client, func() map[string]int {
		mu.Lock()
		defer mu.Unlock()
		return maps.Clone(made)
	}
}

func readPublishedTestJSON(t *testing.T, handler http.Handler, path string, value any) {
	t.Helper()
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, httptest.NewRequest(http.MethodGet, path, nil))
	if err := json.Unmarshal(res.Body.Bytes(), value); res.Code != http.StatusOK || err != nil {
		t.Fatalf("%s returned %d %s", path, res.Code, res.Body)
	}
}

func TestCatalogPublishedKeepsUnknownSeparateAndDeduplicates(t *testing.T) {
	calls := 0
	handler := catalogPublished(func(_ context.Context, id string) (episodeindex.Count, error) {
		calls++
		if id != "12" {
			t.Errorf("unexpected ID %q", id)
		}
		return episodeindex.Count{}, catalog.ErrUnavailable
	})
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/api/catalog/published?ids=12,12", nil))
	var rows map[string]episodeindex.Count
	if err := json.Unmarshal(res.Body.Bytes(), &rows); res.Code != http.StatusOK || err != nil ||
		calls != 1 || len(rows) != 1 || rows["12"].Status != episodeindex.Unknown {
		t.Fatalf("expected one unknown lookup, got %d calls and %d %s", calls, res.Code, res.Body)
	}
	for _, invalid := range []string{"", "ids=1,2,3", "ids=1,0", "ids=jk:example"} {
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/api/catalog/published?"+invalid, nil))
		if res.Code != http.StatusBadRequest {
			t.Errorf("accepted invalid batch %q", invalid)
		}
	}
}
