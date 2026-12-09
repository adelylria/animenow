package playback

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/editions"
	"github.com/adelylria/animenow/backend/playback/availability"
	"github.com/adelylria/animenow/backend/providerhttp"
	jkplayback "github.com/adelylria/animenow/backend/providers/jkanime/playback"
	"github.com/adelylria/animenow/backend/providers/providertest"
)

func TestAutoAvailabilityPublishesIndexBeforeEpisodeRequests(t *testing.T) {
	path := filepath.Join(t.TempDir(), "counts.json")
	synctest.Test(t, func(t *testing.T) {
		var requests []string
		client := providerhttp.New(providertest.Client(func(r *http.Request) (int, string) {
			requests = append(requests, r.URL.Path)
			return testJKPreviewResponse(t, r)
		}))
		player := New(client, func(_ context.Context, id string) (catalog.Anime, error) {
			return catalog.Anime{ID: id, Title: "Example", StartDate: "2017-10-03", Format: "TV"}, nil
		})
		player.providers = player.providers[:1]
		service := player.AvailabilityScanner()

		expectPublished(t, service, 0, availability.AvailabilityUnknown, 2)
		expectPublished(t, service, 0, availability.AvailabilityUnknown, 2)
		if !slices.Equal(requests, []string{"/example/", "/ajax/episodes/42/1"}) {
			t.Fatalf("preview requested more than the first page: %v", requests)
		}
		assertNoSavedCounts(t, service, path)
		time.Sleep(passInterval)
		expectPublished(t, service, 1, availability.AvailabilityPartial, 2)
		time.Sleep(passInterval)
		expectAuto(t, service, 1, availability.AvailabilityComplete, 0)
		want := []string{"/example/", "/ajax/episodes/42/1", "/example/1/", "/jkplayer/umv", "/ajax/episodes/42/2", "/example/2/"}
		if !slices.Equal(requests, want) {
			t.Errorf("verification did not reuse the preview index: %v", requests)
		}
	})
}

func assertNoSavedCounts(t *testing.T, service *availability.Service, path string) {
	t.Helper()
	if err := service.SaveAvailability(path); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected no stored counts, got %v", err)
	}
}

func expectPublished(t *testing.T, service *availability.Service, count int, status availability.AvailabilityStatus, published int) {
	t.Helper()
	got, err := service.AutoAvailability(t.Context(), "12")
	if err != nil || got.Availability != (availability.Availability{Count: count, Status: status}) ||
		got.PublishedTotal == nil || *got.PublishedTotal != published || got.RetryAfterMs < 1 {
		t.Fatalf("preview %+v (%v), want %d %s with %d published", got, err, count, status, published)
	}
}

func testJKPreviewResponse(t *testing.T, r *http.Request) (int, string) {
	t.Helper()
	switch r.URL.Path {
	case "/example/":
		return 200, `<div class="anime_info"><h3>Example</h3></div><li rel="tipo">Tipo: Serie</li>
<li>Emitido: 03 de Octubre de 2017</li><meta name="csrf-token" content="public-form">
<script>const url='https://jkanime.net/ajax/episodes/42/'</script>`
	case "/ajax/episodes/42/1":
		return 200, `{"current_page":1,"last_page":2,"per_page":1,"total":2,"data":[{"id":1,"number":1}]}`
	case "/ajax/episodes/42/2":
		return 200, `{"current_page":2,"last_page":2,"per_page":1,"total":2,"data":[{"id":2,"number":2}]}`
	case "/example/1/":
		return 200, `<div id="marcar_visto" data-anime="example" data-numero="1" data-title="Example"></div>
<select id="deflang"><option value="1">Japones Sub. Español</option></select>
<a id="btn-show-1" data-id="1" class="servers btn-show lg_1 mode_normal" href="#option1">Magi</a>
<script>
video[1] = '<iframe src="https://jkanime.net/jkplayer/umv?e=a.b-c&t=abcdeabcdeabcdeabcdeabcdeabcdefa"></iframe>';
</script>`
	case "/jkplayer/umv":
		return 200, `<video id="video"><source src="https://cdn.example/video.m3u8"></video>`
	case "/example/2/":
		return 404, ""
	default:
		t.Errorf("unexpected request %s", r.URL)
		return 404, ""
	}
}

func TestAutoAvailabilityPreviewHandlesMissingAndUnavailableIndex(t *testing.T) {
	for _, tt := range []struct {
		name   string
		total  jkplayback.SeriesTotal
		err    error
		status availability.AvailabilityStatus
		retry  time.Duration
	}{
		{"missing series", jkplayback.SeriesTotal{SeriesMissing: true}, nil, availability.AvailabilityComplete, 0},
		{"provider failure", jkplayback.SeriesTotal{}, catalog.ErrUnavailable, availability.AvailabilityUnknown, initialRetry},
	} {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				calls := 0
				unexpected := func(context.Context, *providerhttp.Client, catalog.Anime, string) (editions.ListPage, error) {
					t.Error("attempted to list episodes before identifying the series")
					return editions.ListPage{}, catalog.ErrUnavailable
				}
				service := testAvailability(
					provider{id: providerJKAnime, list: unexpected, publishedTotal: func(context.Context, *providerhttp.Client, catalog.Anime) (jkplayback.SeriesTotal, error) {
						calls++
						return tt.total, tt.err
					}},
					provider{id: providerFansubs, list: unexpected},
				)
				expectAuto(t, service, 0, tt.status, tt.retry)
				expectAuto(t, service, 0, tt.status, tt.retry)
				if calls != 1 {
					t.Errorf("preview queried %d times, want one", calls)
				}
			})
		})
	}
}
