package playback

import (
	"net/http"
	"slices"
	"testing"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/providerhttp"
	"github.com/adelylria/animenow/backend/providers/providertest"
)

func TestCombinedFinalChaptersSeparatePartsAndShareIndex(t *testing.T) {
	t.Parallel()
	const seriesPath = "/shingeki-no-kyojin-the-final-season-kanketsu-hen/"
	const indexPath = "/ajax/episodes/3323/1"
	const series = `<head>
		<meta property="og:url" content="https://jkanime.net/shingeki-no-kyojin-the-final-season-kanketsu-hen/">
		<meta name="csrf-token" content="form"></head>
		<div class="anime_info"><h3>Shingeki no Kyojin: The Final Season - Kanketsu-hen</h3>
		<span>Attack on Titan: Final Season - The Final Chapters</span></div>
		<ul><li rel="tipo"><span>Tipo:</span> Especial</li><li><span>Emitido: </span> Viernes, 03 de Marzo de 2023</li></ul>
		<a id="uep" href="https://jkanime.net/shingeki-no-kyojin-the-final-season-kanketsu-hen/3/">Latest</a>
		<script>const url='https://jkanime.net/ajax/episodes/3323/'</script>`
	const index = `{"current_page":1,"last_page":1,"per_page":16,"total":3,"data":[
		{"id":11,"number":1},{"id":12,"number":2},{"id":13,"number":3}]}`

	var requests []string
	client := providerhttp.New(providertest.Client(func(r *http.Request) (int, string) {
		requests = append(requests, r.Method+" "+r.URL.Path)
		switch r.URL.Path {
		case seriesPath:
			return http.StatusOK, series
		case indexPath:
			return http.StatusOK, index
		default:
			t.Errorf("unexpected upstream request %s %s", r.Method, r.URL.Path)
			return http.StatusNotFound, ""
		}
	}))

	tests := []struct {
		name    string
		anime   catalog.Anime
		chapter string
		sibling string
	}{
		{
			name: "first special",
			anime: catalog.Anime{
				ID: "46038", Title: "Attack on Titan: The Final Season - Final Chapters Part 1",
				CatalogSlug: "shingeki-no-kyojin-the-final-season-part-3",
				StartDate:   "2023-03-03", Format: "special", Status: "finished", EpisodeCount: 1,
				AlternateTitles: []string{"Shingeki no Kyojin: The Final Season Kanketsu-Hen (Zenpen)"},
			},
			chapter: "1", sibling: "2",
		},
		{
			name: "second special",
			anime: catalog.Anime{
				ID: "47132", Title: "Attack on Titan: The Final Season - Final Chapters Part 2",
				CatalogSlug: "shingeki-no-kyojin-the-final-season-part-4",
				StartDate:   "2023-11-04", Format: "special", Status: "finished", EpisodeCount: 1,
				AlternateTitles: []string{"Shingeki no Kyojin: The Final Season Kanketsu-Hen (Kouhen)"},
			},
			chapter: "2", sibling: "1",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			before := len(requests)
			assertFinalSpecialDoesNotAdvertise(t, client, tt.anime, tt.sibling, "3")
			if len(requests) != before {
				t.Errorf("out-of-range playback sent upstream requests: %v", requests[before:])
			}
			assertFinalSpecialPublishedChapter(t, client, tt.anime, tt.chapter)
		})
	}

	want := []string{"GET " + seriesPath, "POST " + indexPath}
	if !slices.Equal(requests, want) {
		t.Errorf("upstream requests = %v, want %v", requests, want)
	}
}

func assertFinalSpecialDoesNotAdvertise(t *testing.T, client *providerhttp.Client, anime catalog.Anime, numbers ...string) {
	t.Helper()
	for _, number := range numbers {
		items, err := Advertised(t.Context(), client, anime, number)
		if err != nil || len(items) != 0 {
			t.Errorf("advertised chapter %s = %+v, %v", number, items, err)
		}
	}
}

func assertFinalSpecialPublishedChapter(t *testing.T, client *providerhttp.Client, anime catalog.Anime, chapter string) {
	t.Helper()
	ctx := t.Context()
	total, err := PublishedTotal(ctx, client, anime)
	if err != nil || total != (SeriesTotal{Total: 1, IndexKnown: true}) {
		t.Fatalf("published total = %+v, %v", total, err)
	}
	page, err := Published(ctx, client, anime, 1, "")
	if err != nil || page.Total != 1 || page.Pages != 1 || page.Latest != chapter ||
		len(page.Episodes) != 1 || page.Episodes[0].Number != chapter {
		t.Fatalf("published chapter = %+v, %v, want only chapter %s", page, err, chapter)
	}
}
