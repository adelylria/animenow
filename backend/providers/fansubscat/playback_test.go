package fansubscat

import (
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/providerhttp"
	"github.com/adelylria/animenow/backend/providers/providertest"
)

func TestLookupBindsVersionNumberAndEmbed(t *testing.T) {
	const search = `<a class="autocomplete-item" href="https://anime.fansubs.cat/example/grup"><div class="autocomplete-name">Example</div></a>`
	const page = `<meta property="og:title" content="Example | Anime en català | Fansubs.cat"><h2 class="series-title">Example</h2>
	<div class="series-additional-data">Studio • 2000 • 20 capítols</div>
	<div class="version-tab" data-version-id="2" data-version-slug="example/grup" data-version-title="Example"></div>
	<div class="version-content" id="version-content-2"><div class="version-fansub-name">Grup</div>
	<div class="file-launcher episode" data-episode-id="3" data-file-id="4" data-title-short="Capítol 2,5: Inici"></div></div>
	<div class="version-tab" data-version-id="5" data-version-slug="example/fandub" data-version-title="Example"><span class="fa-microphone-lines"></span></div>
	<div class="version-content" id="version-content-5"><div class="version-fansub-name">Fandub</div>
	<div class="file-launcher episode" data-episode-id="3" data-file-id="6" data-title-short="Capítol 2,5: Inici"></div></div>`
	var calls int
	client := providerhttp.New(providertest.Client(func(r *http.Request) (int, string) {
		calls++
		switch r.URL.Path {
		case "/autocomplete.php":
			return 200, search
		case "/example/grup":
			return 200, page
		case "/embed/6":
			return 200, `<span class="embed-data" data-file-id="` + strings.TrimPrefix(r.URL.Path, "/embed/") + `"></span>`
		default:
			t.Errorf("unexpected request %s", r.URL)
			return 404, ""
		}
	}))
	anime := catalog.Anime{Title: "Example", StartDate: "2000-09-21"}
	for range 2 {
		entries, err := Lookup(t.Context(), client, anime, "2.5")
		if err != nil || len(entries) != 1 || entries[0].Audio != "ca" || entries[0].Language != "" {
			t.Fatalf("got %+v (%v)", entries, err)
		}
	}
	for _, x := range []struct{ date, episode string }{{"2001-09-21", "2.5"}, {"2000-09-21", "2"}} {
		anime.StartDate = x.date
		found, err := Lookup(t.Context(), client, anime, x.episode)
		if err != nil || len(found) > 0 || calls != 3 {
			t.Fatalf("unexpected match or repeated request: got %d calls %d matches, err=%v", calls, len(found), err)
		}
	}
}

func TestLiveFansubsPlayback(t *testing.T) {
	if os.Getenv("ANIMENOW_LIVE") != "1" {
		t.Skip("live provider")
	}
	client := providerhttp.New(nil)
	for _, ep := range []struct{ number, id string }{{"1162", "20856"}, {"1089", "16457"}, {"1092.5", "16461"}} {
		items, err := Lookup(t.Context(), client, catalog.Anime{Title: "One Piece", StartDate: "1999-10-20"}, ep.number)
		verified := false
		for _, item := range items {
			if item.Host.URL == origin+"/embed/"+ep.id && item.Language == "ca" && item.Group == "Yohoho Scanlation" {
				verified = true
			}
		}
		if err != nil || !verified {
			t.Errorf("One Piece %s, editions=%d, err=%v", ep.number, len(items), err)
		}
	}
}
