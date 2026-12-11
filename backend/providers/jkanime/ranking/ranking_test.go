package ranking

import (
	"net/http"
	"slices"
	"testing"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/providerhttp"
	"github.com/adelylria/animenow/backend/providers/jkanime/site"
	"github.com/adelylria/animenow/backend/providers/providertest"
)

// card is a series card as JKAnime's ranking lays it out.
func card(href, cover, users, title string) string {
	return `<div class="col-lg-2 col-md-6 col-sm-6"><div class="anime__item">
<a  href="` + href + `"><div class="g-0 anime__item__pic set-bg" data-setbg="` + cover + `">
<span class="tags">` + users + `</span></div></a>
<div class="anime__item__text"><h5><a  href="` + href + `">` + title + `</a></h5></div>
<div id="ainfo"><div class="title">` + title + `</div></div></div></div>`
}

func TestWatchingReadsTheFirstBlockOnce(t *testing.T) {
	poster := site.PosterBase + "una-serie.jpg"
	watching := card("/una-serie/", poster, "14304 usuarios", "Una serie") +
		card("https://jkanime.net/otra-serie/", "https://example.org/otra.jpg", "7.060 usuarios", "Otra serie") +
		card("/una-serie/", poster, "1 usuarios", "Una serie repetida") +
		card("//other.example/serie/", poster, "9 usuarios", "Otro origen") +
		card("/una-serie/3/", poster, "9 usuarios", "Un episodio") +
		card("/sin-titulo/", poster, "9 usuarios", "") +
		card("/sin-cifra/", poster, "", "Sin cifra") +
		card("/cifra-rara/", poster, "-5 usuarios", "Cifra rara")
	// JKAnime gives the block of series already watched the same class.
	body := `<h3>Ranking animes guardados como mirando</h3><div class="row page_mirando mt-3 mb-3">` + watching + `</div>
<h3>Ranking animes guardados como visto</h3><div class="row page_mirando mt-3 mb-3">` +
		card("/vista/", poster, "99999 usuarios", "Vista") + `</div>`
	calls := 0
	client := providerhttp.New(providertest.Client(func(r *http.Request) (int, string) {
		calls++
		if r.URL.String() != site.Origin+"ranking" {
			t.Errorf("unexpected navigation %s", r.URL)
		}
		return http.StatusOK, body
	}))
	want := []catalog.RankedSeries{
		{Title: "Una serie", Slug: "una-serie", Cover: poster, Watching: 14304},
		{Title: "Otra serie", Slug: "otra-serie", Watching: 7060},
		{Title: "Sin cifra", Slug: "sin-cifra", Cover: poster},
		{Title: "Cifra rara", Slug: "cifra-rara", Cover: poster},
	}
	for range 2 {
		got, err := Watching(t.Context(), client)
		if err != nil || !slices.Equal(got.Entries, want) {
			t.Fatalf("got %+v, %v", got, err)
		}
	}
	if calls != 1 {
		t.Errorf("got %d upstream requests for two visits", calls)
	}
}

func TestWatchingRejectsUnrecognizedPages(t *testing.T) {
	for name, body := range map[string]string{
		"without the ranking": "<html><title>Error</title></html>",
		"without series":      `<div class="row page_mirando">` + card("//other.example/serie/", "", "9 usuarios", "Otro") + `</div>`,
	} {
		client := providerhttp.New(providertest.Client(func(*http.Request) (int, string) {
			return http.StatusOK, body
		}))
		if _, err := Watching(t.Context(), client); err != providerhttp.ErrUnavailable {
			t.Errorf("%s: got %v, want unavailable", name, err)
		}
	}
	failing := providerhttp.New(providertest.Client(func(*http.Request) (int, string) {
		return http.StatusServiceUnavailable, ""
	}))
	if _, err := Watching(t.Context(), failing); err == nil {
		t.Error("a failed request gave a ranking")
	}
}
