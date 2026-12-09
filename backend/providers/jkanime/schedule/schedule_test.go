package schedule

import (
	"net/http"
	"strings"
	"testing"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/providerhttp"
	"github.com/adelylria/animenow/backend/providers/jkanime/site"
	"github.com/adelylria/animenow/backend/providers/providertest"
)

func TestProgrammingReadsAndCachesPublicTabs(t *testing.T) {
	const card = `<a href="https://jkanime.net/serie/16.5/"><img src="ad.jpg" data-animepic="` + site.PosterBase + `serie.jpg">
<span class="badge badge-secondary">Hoy</span><h5 class="card-title">Una serie</h5></a>`
	const invalid = `<a href="//other.example/serie/1/"><h5 class="card-title">Otro origen</h5></a>`
	body := `<div id="animes" class="tab-pane active">` + card + card + invalid + `</div>
<div id="donghuas" class="tab-pane">` + strings.ReplaceAll(card, "/serie/", "/donghua/") + `</div>
<div id="ovas" class="tab-pane">` + strings.NewReplacer("/serie/", "/ova/", "Una serie</h5>", "Una serie - 16.5</h5>").Replace(card) + `</div>
<aside>` + card + `</aside><div id="hentai" class="tab-pane">` + card + `</div>`
	calls := 0
	client := providerhttp.New(providertest.Client(func(r *http.Request) (int, string) {
		calls++
		if r.URL.String() != site.Origin {
			t.Errorf("unexpected navigation %s", r.URL)
		}
		return http.StatusOK, body
	}))
	for range 2 {
		got, err := Programming(t.Context(), client)
		if err != nil || len(got.Entries) != 3 {
			t.Fatalf("got %+v, %v", got, err)
		}
		want := catalog.ScheduleEntry{Title: "Una serie", Slug: "serie", Episode: "16.5", Category: "anime", DateLabel: "Hoy", Cover: site.PosterBase + "serie.jpg"}
		if got.Entries[0] != want || got.Entries[1].Category != "donghua" || got.Entries[2].Category != "ova" {
			t.Fatalf("invalid cards: %+v", got.Entries)
		}
		if got.Entries[2].Title != "Una serie" {
			t.Errorf("OVA title includes episode number: %q", got.Entries[2].Title)
		}
	}
	if calls != 1 {
		t.Errorf("got %d upstream requests for two visits", calls)
	}
}

func TestWeeklyScheduleRetainsFullTitleAndDay(t *testing.T) {
	// JKAnime can use the full romanized title as the poster filename.
	cover := site.PosterBase + strings.Repeat("anime-con-titulo-largo-", 10) + ".jpg"
	card := `<div class="box img" title="Una serie con un título largo"><img src="` + cover + `">
<a href="/una-serie/" class="shadowTitle"><h3>Una serie con…</h3></a>
<div class="last"><span>Último capítulo: 9 </span><time>hace 5 horas </time></div></div>`
	body := `<h2 class="horarioh2">Horario Temporada Otoño 2026 ( Octubre - Noviembre - Diciembre )</h2>
<div class="box semana"><h2><i></i> Miércoles </h2>` + card + card + `</div>
<div class="box semana"><h2>Jueves</h2></div>
<div class="box semana"><h2>Sábado</h2>` + strings.ReplaceAll(card, site.PosterBase, "https://example.org/") + `</div>`
	client := providerhttp.New(providertest.Client(func(r *http.Request) (int, string) {
		if r.URL.String() != site.Origin+"horario/" {
			t.Errorf("unexpected navigation %s", r.URL)
		}
		return http.StatusOK, body
	}))
	result, err := WeeklySchedule(t.Context(), client)
	if err != nil || result.Season != "Otoño 2026" || len(result.Days) != 3 {
		t.Fatalf("got %+v, %v", result, err)
	}
	midweek := result.Days[0]
	if midweek.Day != 3 || len(midweek.Entries) != 1 {
		t.Fatalf("Wednesday %+v", midweek)
	}
	want := catalog.ScheduleEntry{
		Title: "Una serie con un título largo", Slug: "una-serie", Episode: "9", Cover: cover, DateLabel: "hace 5 horas",
	}
	if midweek.Entries[0] != want || result.Days[1].Entries == nil || result.Days[2].Entries[0].Cover != "" {
		t.Errorf("unexpected weekday records %+v", result.Days)
	}
}

func TestSchedulesRejectUnrecognizedDocuments(t *testing.T) {
	client := providerhttp.New(providertest.Client(func(*http.Request) (int, string) {
		return http.StatusOK, "<html><title>Error</title></html>"
	}))
	if _, err := Programming(t.Context(), client); err != providerhttp.ErrUnavailable {
		t.Errorf("programming: got %v, want unavailable", err)
	}
	if _, err := WeeklySchedule(t.Context(), client); err != providerhttp.ErrUnavailable {
		t.Errorf("weekly: got %v, want unavailable", err)
	}
}
