package playback

import (
	"errors"
	"net/http"
	"os"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/providerhttp"
	"github.com/adelylria/animenow/backend/providers/providertest"
)

// exampleSeries is the series page of the episodes these tests publish.
const exampleSeries = `<div class="anime_info"><h3>Example</h3></div><li rel="tipo">Tipo: Serie</li><li>Emitido: 03 de Octubre de 2017</li>`

func TestResolveChecksOnlyTheSelectedPlayer(t *testing.T) {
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
			return 200, exampleSeries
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

func TestTenguPlaysOnlyPreparedCopies(t *testing.T) {
	const queued = `<script src="https://cdn.jkdesa.com/assets/dplayer-1.27.js"></script>
	<div id="hlsload">Procesando en cola finished #1062. Regresa en ~354 minutos.</div>`
	const prepared = `<script src="https://cdn.jkdesa.com/assets/dplayer-1.27.js"></script>
	<div id="hlsload"></div><div id="mse"></div>
	<script>window.dp = new DPlayer({container: document.getElementById('mse')});</script>`
	for _, tc := range []struct {
		name, player string
		want         error
	}{
		{"queued copy", queued, catalog.ErrNotFound},
		{"prepared copy", prepared, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				if err := resolveTenguCopy(t, tc.player); !errors.Is(err, tc.want) {
					t.Errorf("resolved with error %v, want %v", err, tc.want)
				}
			})
		})
	}
}

// resolveTenguCopy publishes an episode whose only copy plays in Tengu with
// the given player page, and resolves that copy.
func resolveTenguCopy(t *testing.T, player string) error {
	t.Helper()
	pages := map[string]string{
		"/example/": exampleSeries,
		"/example/1/": `<div id="marcar_visto" data-anime="example" data-numero="1" data-title="Example"></div>
		<select id="deflang"><option value="1">Japones Sub. Español</option></select>
		<a id="btn-show-0" data-id="0" class="servers btn-show lg_1 mode_normal" href="#option0">Tengu</a>
		<script>
		video[0] = '<iframe src="https://jkanime.net/jkplayer/tengu?u=MTIzX19jb3B5X19maW5pc2hlZA==&t=abcdeabcdeabcdeabcdeabcdeabcdefa&op=MQ=="></iframe>';
		</script>`,
		"/jkplayer/tengu": player,
	}
	client := providerhttp.New(providertest.Client(func(r *http.Request) (int, string) {
		page, ok := pages[r.URL.Path]
		if !ok {
			t.Errorf("unexpected request %q", r.URL.Path)
			return http.StatusNotFound, ""
		}
		return http.StatusOK, page
	}))
	anime := catalog.Anime{Title: "Example", StartDate: "2017-10-03", Format: "TV"}
	items, err := Advertised(t.Context(), client, anime, "1")
	if err != nil || len(items) != 1 || items[0].Host.Kind != "jk-tengu" {
		t.Fatalf("advertised %+v, %v", items, err)
	}
	result, err := Resolve(t.Context(), client, anime, "1", items[0].ID)
	if err == nil && result.ID != items[0].ID {
		t.Errorf("resolved %s, want %s", result.ID, items[0].ID)
	}
	return err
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
