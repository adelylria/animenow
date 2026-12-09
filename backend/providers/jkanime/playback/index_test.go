package playback

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/providerhttp"
	"github.com/adelylria/animenow/backend/providers/jkanime/site"
	"github.com/adelylria/animenow/backend/providers/providertest"
)

func chapterIndexResponse(t *testing.T, r *http.Request) (int, string) {
	t.Helper()
	const form = `<div class="anime_info"><h3>Example</h3><p class="scroll">El viaje<br>empieza.</p></div><li rel="tipo">Tipo: Serie</li>
		<li>Emitido: 03 de Octubre de 2017</li><meta name="csrf-token" content="form">
		<script>const url='https://jkanime.net/ajax/episodes/42/'</script><a id="uep" href="https://jkanime.net/example/10/">Latest</a>`
	const first = `{"current_page":1,"last_page":3,"per_page":2,"total":5,"data":[
		{"id":11,"number":1,"title":"Example 1","image":"jkvideo_first.jpg"},
		{"id":12,"number":2.5,"title":"Especial","image":"https://outside.example/other.jpg"}]}`
	const last = `{"current_page":3,"last_page":3,"per_page":2,"total":5,
		"data":[{"id":20,"number":10,"title":"Example - 10"}]}`
	const exact = `[{"id":19,"number":9,"title":"Capítulo intermedio"},{"id":119,"number":99}]`
	if r.URL.Path == "/example/" {
		return 200, form
	}
	if r.Method != "POST" || r.Referer() != site.Origin+"example/" || r.FormValue("_token") != "form" {
		t.Errorf("unexpected form on %s", r.URL.Path)
	}
	switch r.URL.Path {
	case "/ajax/episodes/42/1":
		return 200, first
	case "/ajax/episodes/42/3":
		return 200, last
	case "/ajax/search_episode/42/9":
		return 200, exact
	case "/ajax/search_episode/42/8":
		return 200, "[]"
	default:
		t.Errorf("unexpected request %s", r.URL.Path)
		return 404, ""
	}
}

func TestPublishedReadsOnlyRequestedIndexPagesAndSearch(t *testing.T) {
	anime := catalog.Anime{ID: "10", Title: "Example", StartDate: "2017-10-03", Format: "TV"}
	count := make(map[string]int)
	client := providerhttp.New(providertest.Client(func(r *http.Request) (int, string) {
		count[r.URL.Path]++
		return chapterIndexResponse(t, r)
	}))
	page, err := Published(t.Context(), client, anime, 1, "")
	assertFirstPublishedPage(t, page, err)
	for _, tc := range []struct {
		number        string
		page, matches int
	}{{"10", 3, 1}, {"9", 0, 1}, {"8", 0, 0}} {
		got, err := Published(t.Context(), client, anime, 1, tc.number)
		if err != nil || got.Page != tc.page || len(got.Episodes) != tc.matches || tc.matches != 0 && got.Episodes[0].Number != tc.number {
			t.Errorf("search %s: %+v, %v", tc.number, got, err)
		}
	}
	if _, err := Published(t.Context(), client, anime, 1, "../"); !errors.Is(err, catalog.ErrInvalidInput) {
		t.Fatal("invalid number accepted", err)
	}
	for path, n := range count {
		if n != 1 {
			t.Errorf("repeated upstream request %s: %d", path, n)
		}
	}
}

func assertFirstPublishedPage(t *testing.T, page IndexPage, err error) {
	t.Helper()
	if err != nil || page.Total != 5 || page.Pages != 3 || page.PageSize != 2 || page.Latest != "10" || len(page.Episodes) != 2 {
		t.Fatalf("first page %+v, %v", page, err)
	}
	wantSynopsis := catalog.Introduction{Text: "El viaje empieza.", URL: site.Origin + "example/"}
	if page.Synopsis == nil || *page.Synopsis != wantSynopsis {
		t.Errorf("first page synopsis = %+v, want %+v", page.Synopsis, wantSynopsis)
	}
	if e := page.Episodes[0]; e.Title != "" || !strings.HasSuffix(e.Thumbnail, "/video/image_thumb/jkvideo_first.jpg") {
		t.Fatalf("first chapter %+v", e)
	}
	if e := page.Episodes[1]; e.Title != "Especial" || e.Number != "2.5" || e.Thumbnail != "" {
		t.Fatalf("special chapter %+v", e)
	}
}

func TestPublishedKeepsSynopsisWithAnEmptyIndex(t *testing.T) {
	const form = `<div class="anime_info"><h3>Example</h3><p class="scroll">La aventura continúa.</p></div>
		<li rel="tipo">Tipo: Serie</li><li>Emitido: 03 de Octubre de 2017</li>
		<meta name="csrf-token" content="form"><script>const url='https://jkanime.net/ajax/episodes/42/'</script>`
	client := providerhttp.New(providertest.Client(func(r *http.Request) (int, string) {
		switch r.URL.Path {
		case "/example/":
			return http.StatusOK, form
		case "/ajax/episodes/42/1":
			return http.StatusOK, `{"current_page":1,"last_page":1,"per_page":16,"total":0,"data":[]}`
		default:
			t.Errorf("unexpected request %s", r.URL)
			return http.StatusNotFound, ""
		}
	}))
	anime := catalog.Anime{ID: "10", Title: "Example", StartDate: "2017-10-03", Format: "TV"}
	page, err := Published(t.Context(), client, anime, 1, "")
	if err != nil || page.Total != 0 || len(page.Episodes) != 0 || page.Synopsis == nil ||
		page.Synopsis.Text != "La aventura continúa." {
		t.Fatalf("empty index = %+v, %v", page, err)
	}
}
