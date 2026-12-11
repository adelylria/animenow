package playback

import (
	"fmt"
	"maps"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/providerhttp"
	"github.com/adelylria/animenow/backend/providers/providertest"
)

type scheduledMatch struct {
	slug  string
	title string
}

func matchSchedule(entries ...scheduledMatch) string {
	var cards strings.Builder
	cards.WriteString(`<div class="semana"><h2>Lunes</h2>`)
	for _, entry := range entries {
		fmt.Fprintf(&cards, `<div class="img" title="%s"><a class="shadowTitle" href="/%s/"></a>
			<div class="last"><span>Último capítulo: 9</span></div></div>`, entry.title, entry.slug)
	}
	cards.WriteString(`</div>`)
	return cards.String()
}

func matchingSeriesPage(entry scheduledMatch, id, premiere, alias string) string {
	return fmt.Sprintf(`<meta property="og:url" content="https://jkanime.net/%s/">
		<div class="anime_info"><h3>%s</h3><span>%s</span></div>
		<li rel="tipo">Tipo: ONA</li><li>Emitido: %s</li>
		<meta name="csrf-token" content="form"><script>const url='https://jkanime.net/ajax/episodes/%s/'</script>`,
		entry.slug, entry.title, alias, premiere, id)
}

const publishedMatchPage = `{"current_page":1,"last_page":1,"per_page":16,"total":2,
	"data":[{"id":11,"number":1},{"id":12,"number":2}]}`

func TestPublishedAiringSeriesShareOneScheduleRequest(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		first := scheduledMatch{slug: "cronica-astral-2026", title: "Crónica Astral 1/2 2nd Season (2026)"}
		second := scheduledMatch{slug: "suisei-no-kiseki", title: "Suisei no Kiseki"}
		pages := map[string]string{
			"/horario/":             matchSchedule(first, second),
			"/" + first.slug + "/":  matchingSeriesPage(first, "42", "31 de Octubre de 2026", ""),
			"/" + second.slug + "/": matchingSeriesPage(second, "57", "01 de Noviembre de 2026", ""),
			"/ajax/episodes/42/1":   publishedMatchPage,
			"/ajax/episodes/57/1":   publishedMatchPage,
		}
		requests := map[string]int{}
		client := providerhttp.New(providertest.Client(func(r *http.Request) (int, string) {
			path := r.URL.Path
			requests[path]++
			page, ok := pages[path]
			if !ok {
				t.Errorf("unexpected upstream path %s", path)
				return http.StatusNotFound, ""
			}
			return http.StatusOK, page
		}))
		for _, anime := range []catalog.Anime{
			{ID: "41", Title: "Crónica Astral ½ II", Format: "TV", StartDate: "2026-11-01", Status: "current"},
			{ID: "50", Title: "El rastro del cometa", AlternateTitles: []string{"Suisei no Kiseki"},
				Format: "ONA", StartDate: "2026-11-01", Status: "current"},
		} {
			total, err := PublishedTotal(t.Context(), client, anime)
			if err != nil || !total.IndexKnown || total.Total != 2 {
				t.Fatalf("%s: published total %+v, %v", anime.Title, total, err)
			}
			page, err := Published(t.Context(), client, anime, 1, "")
			if err != nil || page.Total != 2 || len(page.Episodes) != 2 {
				t.Fatalf("%s: published page %+v, %v", anime.Title, page, err)
			}
		}
		want := map[string]int{
			"/horario/": 1, "/" + first.slug + "/": 1, "/" + second.slug + "/": 1,
			"/ajax/episodes/42/1": 1, "/ajax/episodes/57/1": 1,
		}
		if !maps.Equal(requests, want) {
			t.Errorf("upstream requests %v, want %v", requests, want)
		}
	})
}

type translatedScheduleCase struct {
	name        string
	entries     []scheduledMatch
	alias       string
	wantVisited bool
	wantMatch   bool
}

func TestPublishedTranslatedScheduleTitleNeedsPublisherConfirmation(t *testing.T) {
	anime := catalog.Anime{ID: "52", Title: "Chronicles of Yozakura Season 2 Part 2",
		Format: "TV", StartDate: "2026-11-03", Status: "current"}
	release := scheduledMatch{slug: "yozakura-no-kiroku-season-2-part-2", title: "Yozakura no Kiroku 2nd Season Part 2"}
	previous := scheduledMatch{slug: "yozakura-no-kiroku-season-2-part-1", title: "Yozakura no Kiroku 2nd Season Part 1"}
	homonym := scheduledMatch{slug: "yozakura-no-uta-season-2-part-2", title: "Yozakura no Uta 2nd Season Part 2"}

	for _, tc := range []translatedScheduleCase{
		{name: "verified alias", entries: []scheduledMatch{release, previous}, alias: anime.Title, wantVisited: true, wantMatch: true},
		{name: "similar alias", entries: []scheduledMatch{release}, alias: "Chronicles of Yozakura Season 2 Part 1", wantVisited: true},
		{name: "only previous part", entries: []scheduledMatch{previous}, alias: anime.Title},
		{name: "multiple possible matches", entries: []scheduledMatch{release, homonym}, alias: anime.Title},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				checkTranslatedScheduleMatch(t, anime, release, previous, homonym, tc)
			})
		})
	}
}

func checkTranslatedScheduleMatch(t *testing.T, anime catalog.Anime, release, previous, homonym scheduledMatch, tc translatedScheduleCase) {
	t.Helper()
	var visited bool
	client := providerhttp.New(providertest.Client(func(r *http.Request) (int, string) {
		switch r.URL.Path {
		case "/horario/":
			return http.StatusOK, matchSchedule(tc.entries...)
		case "/" + release.slug + "/":
			visited = true
			return http.StatusOK, matchingSeriesPage(release, "42", "03 de Noviembre de 2026", tc.alias)
		case "/" + previous.slug + "/", "/" + homonym.slug + "/":
			t.Errorf("visited unrelated series %s", r.URL.Path)
		case "/ajax/episodes/42/1":
			if !tc.wantMatch {
				t.Error("requested episodes before confirming the series")
			}
			return http.StatusOK, publishedMatchPage
		}
		return http.StatusNotFound, ""
	}))
	total, err := PublishedTotal(t.Context(), client, anime)
	if err != nil || total.IndexKnown != tc.wantMatch || total.SeriesMissing == tc.wantMatch {
		t.Errorf("published total %+v, %v, want match %t", total, err, tc.wantMatch)
	}
	if visited != tc.wantVisited {
		t.Errorf("visited candidate = %t, want %t", visited, tc.wantVisited)
	}
}

func TestPublishedPremiereWindowFollowsTitleEvidence(t *testing.T) {
	anime := catalog.Anime{ID: "41", Title: "La espada errante 2nd Season", AlternateTitles: []string{"The Wandering Blade Season 2"},
		Format: "TV", StartDate: "2026-10-01", Status: "current"}
	own := scheduledMatch{slug: "espada-errante-ii", title: "La espada errante II"}
	translated := scheduledMatch{slug: "wandering-blade-2", title: "The Wandering Blade Season 2"}
	for _, tc := range []struct {
		name    string
		release scheduledMatch
		date    string
		match   bool
	}{
		{"own title after a postponement", own, "29 de Enero de 2027", true},
		{"own title a year later", own, "01 de Octubre de 2027", false},
		{"alternate title a month later", translated, "31 de Octubre de 2026", true},
		{"alternate title 31 days later", translated, "01 de Noviembre de 2026", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				release := tc.release
				client := providerhttp.New(providertest.Client(func(r *http.Request) (int, string) {
					switch r.URL.Path {
					case "/horario/":
						return http.StatusOK, matchSchedule(release)
					case "/" + release.slug + "/":
						return http.StatusOK, matchingSeriesPage(release, "42", tc.date, "")
					case "/ajax/episodes/42/1":
						return http.StatusOK, publishedMatchPage
					default:
						return http.StatusNotFound, ""
					}
				}))
				total, err := PublishedTotal(t.Context(), client, anime)
				if err != nil || total.IndexKnown != tc.match {
					t.Errorf("published total %+v, %v, want match %t", total, err, tc.match)
				}
			})
		})
	}
}
