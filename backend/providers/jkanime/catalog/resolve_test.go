package catalog

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/providerhttp"
	"github.com/adelylria/animenow/backend/providers/providertest"
	"golang.org/x/net/html"
)

type publisherSeries struct {
	title, alias, kind, premiere, episodes string
}

func (p publisherSeries) page() string {
	return fmt.Sprintf(`<h1 class="anime-title">%s</h1><div class="anime-alt-title">%s</div>
		<dl><dt>Tipo</dt><dd>%s</dd><dt>Emitido</dt><dd>%s</dd><dt>Episodios</dt><dd>%s</dd></dl>`,
		p.title, p.alias, p.kind, p.premiere, p.episodes)
}

func (p publisherSeries) parse(t *testing.T) SeriesPage {
	t.Helper()
	doc, err := html.Parse(strings.NewReader(p.page()))
	if err != nil {
		t.Fatal(err)
	}
	return SeriesPage{Doc: doc}
}

func TestPremiereWindowFollowsTitleEvidence(t *testing.T) {
	airing := catalog.Anime{Title: "Suisei no Kiseki", AlternateTitles: []string{"Comet Miracle"},
		Format: "TV", Status: "finished", StartDate: "2026-07-05", EpisodeCount: 12}
	shortened := catalog.Anime{Title: "Kekkon no Hanashi: 365 Days", Format: "TV", Status: "finished",
		StartDate: "2026-07-05", EpisodeCount: 12}
	for _, tc := range []struct {
		name   string
		anime  catalog.Anime
		series publisherSeries
		want   bool
	}{
		{"own title a day earlier", airing, publisherSeries{"Suisei no Kiseki", "", "Serie", "04 de Julio de 2026", "12"}, true},
		{"own title after a postponement", airing, publisherSeries{"Suisei no Kiseki", "", "Serie", "02 de Noviembre de 2026", "12"}, true},
		{"own title half a year later", airing, publisherSeries{"Suisei no Kiseki", "", "Serie", "01 de Enero de 2027", "12"}, true},
		{"own title over half a year later", airing, publisherSeries{"Suisei no Kiseki", "", "Serie", "02 de Enero de 2027", "12"}, false},
		{"two known titles a month later", airing, publisherSeries{"Comet Miracle", "Suisei no Kiseki", "ONA", "05 de Agosto de 2026", "12"}, true},
		{"alternate title a month later", airing, publisherSeries{"Comet Miracle", "", "Serie", "04 de Agosto de 2026", "12"}, true},
		{"alternate title 31 days later", airing, publisherSeries{"Comet Miracle", "", "Serie", "05 de Agosto de 2026", "12"}, false},
		{"page alias alone a month later", airing, publisherSeries{"Hoshi no Kiseki", "Suisei no Kiseki", "Serie", "04 de Agosto de 2026", "12"}, true},
		{"different release type", airing, publisherSeries{"Suisei no Kiseki", "", "Pelicula", "05 de Julio de 2026", "1"}, false},
		{"shortened title on the same day", shortened, publisherSeries{"Kekkon no Hanashi", "", "Serie", "05 de Julio de 2026", "12"}, true},
		{"shortened title with an unknown count", shortened, publisherSeries{"Kekkon no Hanashi", "", "Serie", "06 de Julio de 2026", "?"}, true},
		{"shortened title two days later", shortened, publisherSeries{"Kekkon no Hanashi", "", "Serie", "07 de Julio de 2026", "12"}, false},
		{"shortened title with another count", shortened, publisherSeries{"Kekkon no Hanashi", "", "Serie", "05 de Julio de 2026", "24"}, false},
	} {
		start, _ := time.Parse(time.DateOnly, tc.anime.StartDate)
		keys := animeTitleKeys(tc.anime, "2026")
		if got := tc.series.parse(t).matchingTitle(tc.anime, start, keys) != ""; got != tc.want {
			t.Errorf("%s: matched %t, want %t", tc.name, got, tc.want)
		}
	}
}

func TestSeriesCandidatesPreferPublisherSpelling(t *testing.T) {
	for _, tc := range []struct {
		anime catalog.Anime
		want  []string
	}{
		{catalog.Anime{Title: "Zanting! Rang Wo Cha Gonglüe", Format: "ONA"}, []string{"zanting-rang-wo-cha-gonglue"}},
		{catalog.Anime{Title: "Demon's Crest", Format: "TV"},
			[]string{"demons-crest", "demon-s-crest", "demons-crest-tv", "demon-s-crest-tv"}},
		{catalog.Anime{Title: "Paper Swords TV", Format: "TV"}, []string{"paper-swords-tv"}},
		{catalog.Anime{Title: "!!", Format: "TV"}, nil},
	} {
		if got := seriesCandidates(tc.anime); !slices.Equal(got, tc.want) {
			t.Errorf("%q: candidates %v, want %v", tc.anime.Title, got, tc.want)
		}
	}
}

func TestPublisherFormatsMatchCatalogNeighbours(t *testing.T) {
	for _, tc := range []struct {
		kind, format string
		want         bool
	}{
		{"Pelicula", "movie", true},
		{"Película", "movie", true},
		{"Especial", "special", true},
		{"Especial", "OVA", true},
		{"OVA", "special", true},
		{"ONA", "TV", true},
		{"Serie", "ONA", true},
		{"Serie", "movie", false},
		{"Pelicula", "TV", false},
		{"ONA", "special", false},
		{"", "", false},
	} {
		text := strings.ToLower("Tipo: " + tc.kind)
		if got := matchesFormat(text, strings.ToLower(tc.format)); got != tc.want {
			t.Errorf("%q as %q: %t, want %t", tc.kind, tc.format, got, tc.want)
		}
	}
}

type lookupFixture struct {
	pages map[string]string
	paths []string
}

func (f *lookupFixture) client(t *testing.T) *providerhttp.Client {
	t.Helper()
	return providerhttp.New(providertest.Client(func(r *http.Request) (int, string) {
		f.paths = append(f.paths, r.URL.RequestURI())
		if page, ok := f.pages[r.URL.RequestURI()]; ok {
			return http.StatusOK, page
		}
		return http.StatusNotFound, ""
	}))
}

func directoryListing(entries ...directoryEntry) string {
	var data strings.Builder
	for i, entry := range entries {
		if i > 0 {
			data.WriteByte(',')
		}
		fmt.Fprintf(&data, `{"slug":%q,"title":%q,"type":%q}`, entry.Slug, entry.Title, entry.Format)
	}
	return `<script>var animes = {"current_page":1,"last_page":1,"data":[` + data.String() + `]};</script>`
}

func TestOpenFindsFilmListedInFollowingSeason(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		film := publisherSeries{"Comet Gear Movie 2: Hoshi no Kioku", "", "Pelicula", "12 de Septiembre de 2026", "1"}
		fixture := lookupFixture{pages: map[string]string{
			"/directorio?fecha=2026&temporada=verano": directoryListing(),
			"/directorio?fecha=2026&temporada=oto%C3%B1o": directoryListing(
				directoryEntry{Slug: "comet-gear-movie-2-hoshi-no-kioku", Title: film.title, Format: "Movie"}),
			"/comet-gear-movie-2-hoshi-no-kioku/": film.page(),
		}}
		anime := catalog.Anime{ID: "61", Title: "Comet Gear: The Movie! Hoshi no Kioku", Format: "movie",
			Status: "finished", StartDate: "2026-09-13", EpisodeCount: 1}
		series, err := Open(t.Context(), fixture.client(t), anime)
		if err != nil || series.Slug != "comet-gear-movie-2-hoshi-no-kioku" || series.ExpectedTitle != film.title {
			t.Fatalf("series %q (%q), %v", series.Slug, series.ExpectedTitle, err)
		}
		want := []string{
			"/comet-gear-the-movie-hoshi-no-kioku/",
			"/directorio?fecha=2026&temporada=verano",
			"/directorio?fecha=2026&temporada=oto%C3%B1o",
			"/comet-gear-movie-2-hoshi-no-kioku/",
		}
		if !slices.Equal(fixture.paths, want) {
			t.Errorf("requests %v, want %v", fixture.paths, want)
		}
	})
}

func TestOpenUsesDirectoryForAiringSeriesMissingFromTimetable(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		airing := publisherSeries{"Hoshi no Shimai Kira Kira Part 2", "", "Serie", "01 de Noviembre de 2026", "?"}
		fixture := lookupFixture{pages: map[string]string{
			"/directorio?fecha=2026&temporada=oto%C3%B1o": directoryListing(
				directoryEntry{Slug: "hoshi-no-shimai-kira-kira-part-2", Title: airing.title, Format: "TV"}),
			"/hoshi-no-shimai-kira-kira-part-2/": airing.page(),
		}}
		anime := catalog.Anime{ID: "62", Title: "Hoshi no Shimai KiraKira Part 2", Format: "TV",
			Status: "current", StartDate: "2026-11-04"}
		series, err := Open(t.Context(), fixture.client(t), anime)
		if err != nil || series.Slug != "hoshi-no-shimai-kira-kira-part-2" {
			t.Fatalf("series %q, %v; requests %v", series.Slug, err, fixture.paths)
		}
		if !slices.Contains(fixture.paths, "/horario/") {
			t.Errorf("airing series skipped the timetable: %v", fixture.paths)
		}
	})
}
