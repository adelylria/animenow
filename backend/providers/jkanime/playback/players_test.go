package playback

import (
	"errors"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/providerhttp"
	"github.com/adelylria/animenow/backend/providers/providertest"
)

func TestResolveChecksOnlyTheSelectedPlayer(t *testing.T) {
	const series = `<div class="anime_info"><h3>Example</h3></div><li rel="tipo">Tipo: Serie</li><li>Emitido: 03 de Octubre de 2017</li>`
	const page = `<div id="marcar_visto" data-anime="example" data-numero="1" data-title="Example"></div>
	<select id="deflang"><option value="1">Japones Sub. Español</option></select>
	<a id="btn-show-1" data-id="1" class="servers btn-show lg_1 mode_normal" href="#option1">Magi</a>
	<a id="btn-show-0" data-id="0" class="servers btn-show lg_1 mode_normal" href="#option0">Desu</a>
	<script>
	video[0] = '<iframe src="https://jkanime.net/jkplayer/um?e=a.b-c&t=abcdeabcdeabcdeabcdeabcdeabcdefa&op=MTIz"></iframe>';
	video[1] = '<iframe src="https://jkanime.net/jkplayer/umv?e=a.b-c&t=abcdeabcdeabcdeabcdeabcdeabcdefa"></iframe>';
	</script>`
	var requests []string
	client := providerhttp.New(providertest.Client(func(r *http.Request) (int, string) {
		requests = append(requests, r.URL.Path)
		switch r.URL.Path {
		case "/example/":
			return 200, series
		case "/example/1/":
			return 200, page
		case "/jkplayer/umv":
			return 200, `<video id="video"><source src="https://cdn.example/video.m3u8"></video>`
		case "/jkplayer/um":
			return 200, `<title>Vídeo retirado</title>`
		default:
			t.Errorf("unexpected request %q", r.URL.Path)
			return 404, ""
		}
	}))
	anime := catalog.Anime{Title: "Example", StartDate: "2017-10-03", Format: "TV"}
	items, err := Advertised(t.Context(), client, anime, "1")
	if err != nil || len(items) != 2 || len(requests) != 2 {
		t.Fatalf("advertised %d items with %d requests, error %v", len(items), len(requests), err)
	}
	for range 2 {
		result, err := Resolve(t.Context(), client, anime, "1", items[0].ID)
		if err != nil || result.Host.Kind != "jk-magi" || strings.Join(requests, " ") != "/example/ /example/1/ /jkplayer/umv" {
			t.Fatalf("wrong player or unnecessary transfer, requests %v, error %v", requests, err)
		}
	}
	if _, err := Resolve(t.Context(), client, anime, "1", items[1].ID); !errors.Is(err, catalog.ErrNotFound) {
		t.Fatal("returned an error page as playable", err)
	}
}

func TestLiveJKPlayers(t *testing.T) {
	if os.Getenv("ANIMENOW_LIVE") != "1" {
		t.Skip("live provider")
	}
	client := providerhttp.New(nil)
	anime := catalog.Anime{ID: "10879", Title: "Dragon Ball Super", StartDate: "2015-07-05", Format: "TV"}
	items, err := Advertised(t.Context(), client, anime, "1")
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, item := range items {
		if !strings.HasPrefix(item.Host.Kind, "jk-") || item.Audio != "ja" || item.Language != "es" {
			continue
		}
		verified, err := Resolve(t.Context(), client, anime, "1", item.ID)
		if err != nil || item.ID != verified.ID {
			t.Fatalf("selected %s: %v", item.Host.Kind, err)
		}
		got[item.Host.Kind] = true
	}
	if !got["jk-desu"] || !got["jk-magi"] {
		t.Errorf("missing published players: %v", got)
	}
}
