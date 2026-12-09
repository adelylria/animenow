package fansubscat

import (
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/providerhttp"
	"github.com/adelylria/animenow/backend/providers/providertest"
)

func TestListKeepsSameEpisodeCopiesAndResolvesChosenFileOnly(t *testing.T) {
	var chapters strings.Builder
	const row = `<div class="file-launcher episode" data-episode-id="%s" data-file-id="%d" data-title-short="Capítol %s: Retorn"></div>`
	for i := 1; i <= 21; i++ {
		fmt.Fprintf(&chapters, row, strconv.Itoa(i), 100+i, strconv.Itoa(i))
	}
	for j := range 5 {
		fmt.Fprintf(&chapters, row, "21", 300+j, "21")
	}
	fmt.Fprintf(&chapters, row, "22", 222, "1,5")
	body := `<meta property="og:title" content="Example | Anime en català | Fansubs.cat"><h2 class="series-title">Example</h2><div class="series-additional-data">Studio • 2000</div>
	<div class="version-tab" data-version-id="2" data-version-slug="example/grup" data-version-title="Example"><i class="fa-microphone-lines"></i></div>
	<div class="version-content" id="version-content-2"><div class="version-fansub-name">Grup</div>` + chapters.String() + "</div>"
	var calls int
	client := providerhttp.New(providertest.Client(func(r *http.Request) (int, string) {
		calls++
		switch r.URL.Path {
		case "/autocomplete.php":
			return 200, ""
		case "/example":
			return 200, body
		case "/embed/304":
			return 200, `<span class="embed-data" data-file-id="304"></span>`
		}
		t.Errorf("unexpected request %s", r.URL.Path)
		return 404, ""
	}))
	anime := catalog.Anime{Title: "Example", StartDate: "2000-09-10"}
	first, err := List(t.Context(), client, anime, "")
	if err != nil || len(first.Editions) != 25 || first.Next == "" || first.Editions[5].Episode != "21" || first.Editions[0].EpisodeTitle != "Retorn" {
		t.Fatalf("wrong first page: %d items %s %v", len(first.Editions), first.Next, err)
	}
	next, err := List(t.Context(), client, anime, first.Next)
	if err != nil || next.Next != "" || len(next.Editions) != 2 || next.Editions[0].Episode != "1.5" || calls != 2 {
		t.Fatalf("second page=%+v calls=%d err=%v", next, calls, err)
	}
	id := first.Editions[5].ID
	result, err := Resolve(t.Context(), client, anime, "21", id)
	if err != nil || result.ID != id || calls != 3 {
		t.Fatalf("selected version: %s calls=%d err=%v", result.ID, calls, err)
	}
}

func TestLiveFansubsListing(t *testing.T) {
	if os.Getenv("ANIMENOW_LIVE") != "1" {
		t.Skip("live provider")
	}
	c := providerhttp.New(nil)
	anime := catalog.Anime{Title: "One Piece", StartDate: "1999-10-20"}
	first, err := List(t.Context(), c, anime, "")
	if err != nil || first.Next == "" || len(first.Editions) < catalog.PageSize {
		t.Fatalf("first page: count=%d, err=%v", len(first.Editions), err)
	}
	next, err := List(t.Context(), c, anime, first.Next)
	if err != nil || len(next.Editions) < catalog.PageSize || first.Editions[0].ID == next.Editions[0].ID {
		t.Fatalf("next page: count=%d, err=%v", len(next.Editions), err)
	}
	t.Logf("%d+%d ediciones desde %s y %s", len(first.Editions), len(next.Editions), first.Editions[0].Episode, next.Editions[0].Episode)
	selected := first.Editions[0]
	verified, err := Resolve(t.Context(), c, anime, selected.Episode, selected.ID)
	if err != nil || verified.ID != selected.ID {
		t.Fatalf("resolver %s: %v", selected.Episode, err)
	}
}
