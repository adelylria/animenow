package playback

import (
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/providerhttp"
	jkcatalog "github.com/adelylria/animenow/backend/providers/jkanime/catalog"
	"github.com/adelylria/animenow/backend/providers/jkanime/site"
	"github.com/adelylria/animenow/backend/providers/providertest"
)

const scheduledSeriesHTML = `<head>
	<meta property="og:url" content="https://jkanime.net/serie_2/">
	<meta property="og:image" content="https://cdn.jkdesa.com/assets/images/animes/image/season2.jpg">
	<meta name="csrf-token" content="form"></head>
	<div class="anime_info"><h3>Segunda temporada</h3><p class="scroll">La historia<br>continúa.</p></div>
	<ul><li rel="tipo"><span>Tipo:</span> Serie</li><li>Emitido: Lunes, 05 de Octubre de 2026</li></ul>
	<script>const url='https://jkanime.net/ajax/episodes/42/'</script>`

func TestScheduleSeriesUsesExactSlugAndEpisode(t *testing.T) {
	const episode = `<div id="marcar_visto" data-anime="serie_2" data-numero="7.5" data-title="Título alternativo"></div>
		<select id="deflang"><option value="1">Japones Sub. Español</option></select>
		<a id="btn-show-1" data-id="1" class="servers btn-show lg_1 mode_normal" href="#option1">Magi</a>
		<script>
		video[1] = '<iframe src="https://jkanime.net/jkplayer/umv?e=a.b-c&t=abcdeabcdeabcdeabcdeabcdeabcdefa"></iframe>';
		</script>`
	var requests []string
	client := providerhttp.New(providertest.Client(func(r *http.Request) (int, string) {
		requests = append(requests, r.URL.Path)
		switch r.URL.Path {
		case "/serie_2/":
			return 200, scheduledSeriesHTML
		case "/ajax/episodes/42/1":
			return 200, `{"current_page":1,"last_page":1,"per_page":16,"total":1,"data":[{"id":10,"number":7.5}]}`
		case "/serie_2/7.5/":
			return 200, episode
		case "/jkplayer/umv":
			return 200, `<video><source src="https://cdn.example/video.m3u8"></video>`
		case "/serie_2/8/":
			// A stale link that returns the previous chapter must not play it.
			return 200, episode
		default:
			t.Errorf("unexpected request %s", r.URL)
			return 404, ""
		}
	}))
	ctx := t.Context()
	anime, err := jkcatalog.Series(ctx, client, "serie_2")
	want := catalog.Anime{ID: "jk:serie_2", Title: "Segunda temporada", Description: "La historia continúa.", Format: "tv",
		StartDate: "2026-10-05", Cover: site.PosterBase + "season2.jpg"}
	if err != nil || !reflect.DeepEqual(anime, want) {
		t.Fatalf("series = %+v, %v", anime, err)
	}
	index, err := Published(ctx, client, anime, 1, "")
	if err != nil || index.Latest != "7.5" || index.PublisherID != "42" {
		t.Fatalf("index = %+v, %v", index, err)
	}
	for range 2 {
		checkScheduledMagiPlayer(t, client, anime, "7.5")
	}
	if items, err := Advertised(ctx, client, anime, "8"); err != nil || len(items) != 0 {
		t.Fatalf("incorrect episode identity: %+v, %v", items, err)
	}
	if got := strings.Join(requests, " "); got != "/serie_2/ /ajax/episodes/42/1 /serie_2/7.5/ /jkplayer/umv /serie_2/8/" {
		t.Fatalf("unexpected requests: %s", got)
	}
}

func checkScheduledMagiPlayer(t *testing.T, client *providerhttp.Client, anime catalog.Anime, number string) {
	t.Helper()
	items, err := Advertised(t.Context(), client, anime, number)
	if err != nil || len(items) != 1 {
		t.Fatalf("advertised = %+v, %v", items, err)
	}
	player, err := Resolve(t.Context(), client, anime, number, items[0].ID)
	if err != nil || player.Host.Kind != "jk-magi" || player.Episode != number || player.Audio != "ja" || player.Language != "es" {
		t.Fatalf("player = %+v, %v", player, err)
	}
}

func TestScheduleSeriesRejectsInvalidOrDifferentSlug(t *testing.T) {
	requests := 0
	client := providerhttp.New(providertest.Client(func(r *http.Request) (int, string) {
		requests++
		return 200, scheduledSeriesHTML
	}))
	if _, err := jkcatalog.Series(t.Context(), client, "../serie_2"); !errors.Is(err, catalog.ErrInvalidInput) || requests != 0 {
		t.Fatalf("invalid slug: %v, %d requests", err, requests)
	}
	if _, err := jkcatalog.Series(t.Context(), client, "serie_1"); !errors.Is(err, catalog.ErrNotFound) || requests != 1 {
		t.Fatalf("another season: %v, %d requests", err, requests)
	}
}
