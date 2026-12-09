package playback

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/editions"
	"github.com/adelylria/animenow/backend/providerhttp"
	"github.com/adelylria/animenow/backend/providers/jkanime/site"
	"github.com/adelylria/animenow/backend/providers/providertest"
)

func episodeListResponse(t *testing.T, r *http.Request, fail bool) (int, string) {
	t.Helper()
	const form = `<meta name="csrf-token" content="public-form"><script>const url='https://jkanime.net/ajax/episodes/42/'</script>`
	const identity = `<div class="anime_info"><h3>Example</h3></div><li rel="tipo">Tipo: Serie</li><li>Emitido: 03 de Octubre de 2017</li>`
	numbers := []string{"1", "2.5", "4", "7", "10", "20"}
	switch r.URL.Path {
	case "/example/":
		return 200, identity + form
	case "/ajax/episodes/42/1":
		if r.Method != "POST" || r.FormValue("_token") != "public-form" || r.Referer() != site.Origin+"example/" {
			t.Error("wrong index form")
		}
		var data []string
		for i, n := range numbers {
			data = append(data, fmt.Sprintf(`{"id":%d,"number":%s,"title":"Una aventura"}`, i+1, n))
		}
		return 200, `{"current_page":1,"last_page":1,"data":[` + strings.Join(data, ",") + `]}`
	}
	num := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/example/"), "/")
	if !slices.Contains(numbers, num) {
		t.Errorf("unpublished episode or transfer requested: %s", r.URL.Host+r.URL.Path)
		return 404, ""
	}
	if num == "4" {
		return 404, ""
	}
	if fail && num == "7" {
		return 502, ""
	}
	remote := base64.StdEncoding.EncodeToString([]byte("https://mega.nz/embed/DUBLADO1#" + strings.Repeat("A", 43)))
	return 200, fmt.Sprintf(`<div id="marcar_visto" data-anime="example" data-numero="%s" data-title="Example"></div>
	<select id="deflang"><option value="1">Español latino</option></select><script>var servers = [{"server":"Mega","lang":1,"remote":"%s"}];</script>`, num, remote)
}

func TestListOnlyVisitsPublishedEpisodesWithinWindow(t *testing.T) {
	var requests []string
	var fail bool
	transport := providertest.Client(func(r *http.Request) (int, string) {
		requests = append(requests, r.URL.Path)
		return episodeListResponse(t, r, fail)
	})
	client := providerhttp.New(transport)
	anime := catalog.Anime{Title: "Example", StartDate: "2017-10-03", Format: "TV"}
	var chapters []string
	first, err := ListChapters(t.Context(), client, anime, "", func(items []editions.Edition) {
		chapters = append(chapters, items[0].Episode)
	})
	if err != nil || first.Next == "" || len(first.Editions) != 3 || first.Editions[1].Episode != "2.5" || first.Editions[0].EpisodeTitle != "Una aventura" || len(requests) != 6 {
		t.Fatalf("first page=%+v requests=%v err=%v", first, requests, err)
	}
	if !slices.Equal(chapters, []string{"1", "2.5", "7"}) {
		t.Fatalf("delivered chapters = %v", chapters)
	}
	next, err := List(t.Context(), client, anime, first.Next)
	if err != nil || next.Next != "" || len(next.Editions) != 2 || next.Editions[0].Episode != "10" || len(requests) != 8 {
		t.Fatalf("second page=%+v requests=%v err=%v", next, requests, err)
	}
	before := len(requests)
	if _, err := List(t.Context(), client, anime, "a:1:0!"); err == nil || len(requests) != before {
		t.Fatal("invalid cursor accepted")
	}
	fail = true
	partial, err := List(t.Context(), providerhttp.New(transport), anime, "")
	if err == nil || len(partial.Editions) != 2 || partial.Editions[1].Episode != "2.5" {
		t.Fatalf("missing partial results after provider failure: %d editions, err=%v", len(partial.Editions), err)
	}
}

func TestListChaptersMarksMissingSeries(t *testing.T) {
	var requests []string
	client := providerhttp.New(providertest.Client(func(r *http.Request) (int, string) {
		requests = append(requests, r.URL.Path)
		return http.StatusNotFound, "not found"
	}))
	anime := catalog.Anime{Title: "Example", StartDate: "2017-10-03", Format: "movie"}
	page, err := ListChapters(t.Context(), client, anime, "", nil)
	if err != nil || !page.SeriesMissing || len(page.Editions) != 0 || !slices.Equal(requests, []string{"/example/"}) {
		t.Fatalf("page=%+v requests=%v err=%v", page, requests, err)
	}
}

func TestLiveJKListing(t *testing.T) {
	if os.Getenv("ANIMENOW_LIVE") != "1" {
		t.Skip("live provider")
	}
	client := providerhttp.New(nil)
	for _, anime := range []catalog.Anime{{Title: "One Piece", Format: "TV", StartDate: "1999-10-20"}, {Title: "Black Clover", Format: "TV", StartDate: "2017-10-03"}} {
		first, err := List(t.Context(), client, anime, "")
		if err != nil || first.Next == "" || len(first.Editions) == 0 {
			t.Fatalf("first page %s: %d editions, cursor=%q, err=%v", anime.Title, len(first.Editions), first.Next, err)
		}
		next, err := List(t.Context(), client, anime, first.Next)
		if err != nil || len(next.Editions) == 0 || first.Editions[0].Episode == next.Editions[0].Episode {
			t.Fatalf("next page %s: %d editions, err=%v", anime.Title, len(next.Editions), err)
		}
		for _, p := range []editions.ListPage{first, next} {
			t.Logf("%s: %d ediciones, primer capítulo %s", anime.Title, len(p.Editions), p.Editions[0].Episode)
		}
		selected := first.Editions[0]
		verified, err := Resolve(t.Context(), client, anime, selected.Episode, selected.ID)
		if err != nil || verified.ID != selected.ID {
			t.Fatalf("resolver %s %s: %v", anime.Title, selected.Episode, err)
		}
	}
}
