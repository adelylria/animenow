package pokemon

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/editions"
	"github.com/adelylria/animenow/backend/providerhttp"
	"github.com/adelylria/animenow/backend/providers/providertest"
)

func youtubeVideo(id, status, owner, track string) string {
	return `<script>var ytInitialPlayerResponse = {"playabilityStatus":{"status":"` + status + `"},"videoDetails":{"videoId":"` + id + `","channelId":"` + owner + `","title":"El encuentro"},"captions":{"playerCaptionsTracklistRenderer":{"captionTracks":[{"vssId":"a.es","kind":"` + track + `","languageCode":"es"}],"audioTracks":[{"captionTrackIndices":[0]}]}}};</script>`
}

func TestOfficialSpanishEdition(t *testing.T) {
	for _, tc := range []struct {
		name, status, owner, track string
		shown                      bool
	}{
		{"Spanish audio", "OK", channel, "asr", true},
		{"translated captions", "OK", channel, "standard", false},
		{"regional restriction", "UNPLAYABLE", channel, "asr", false},
		{"another channel", "OK", "another", "asr", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := providerhttp.New(providertest.Client(func(r *http.Request) (int, string) {
				if r.URL.Host != "www.youtube.com" || r.URL.Query().Get("v") != "Otb12UI2HXQ" {
					t.Errorf("unexpected public page %s", r.URL)
				}
				return 200, youtubeVideo("Otb12UI2HXQ", tc.status, tc.owner, tc.track)
			}))
			items, err := Lookup(t.Context(), client, catalog.Anime{ID: "46859"}, "1")
			if err != nil || (len(items) == 1) != tc.shown {
				t.Fatalf("found %d editions, error %v", len(items), err)
			}
		})
	}
}

func TestListVerifiesPublisherReleasesAndReusesLookup(t *testing.T) {
	calls := 0
	client := providerhttp.New(providertest.Client(func(r *http.Request) (int, string) {
		calls++
		id := r.URL.Query().Get("v")
		if id == "bjHevkZCGOM" {
			return 200, youtubeVideo(id, "UNPLAYABLE", channel, "asr")
		}
		if id != "Otb12UI2HXQ" {
			t.Errorf("unexpected video %q", id)
		}
		return 200, youtubeVideo(id, "OK", channel, "asr")
	}))
	anime := catalog.Anime{ID: "46859", Title: "Pokémon Horizons"}
	page, err := List(t.Context(), client, anime, "")
	if err != nil || len(page.Editions) != 1 || page.Next != "2" {
		t.Fatalf("list = %+v, err %v", page, err)
	}
	episode := page.Editions[0]
	if episode.Episode != "1" || episode.Audio != "es" || episode.EpisodeTitle != "El encuentro" || episode.Host.Kind != "external" {
		t.Fatalf("unexpected episode %+v", episode)
	}
	opened, err := Lookup(t.Context(), client, anime, "1")
	if err != nil || len(opened) != 1 || opened[0].ID != episode.ID || calls != 2 {
		t.Fatalf("lookup = %+v, error %v, requests %d", opened, err, calls)
	}
	if _, err := List(t.Context(), nil, anime, "1"); !errors.Is(err, providerhttp.ErrInvalidInput) {
		t.Errorf("invalid cursor: %v", err)
	}
}

func TestEpisodesStayOnYouTubeEvenWhenEmbeddable(t *testing.T) {
	// Pokémon España restricts its embeds to chosen sites (error 150 in the app),
	// so playableInEmbed must not move these episodes into the app's player.
	page := strings.Replace(youtubeVideo("Otb12UI2HXQ", "OK", channel, "asr"), `"status":"OK"`, `"status":"OK","playableInEmbed":true`, 1)
	client := providerhttp.New(providertest.Client(func(*http.Request) (int, string) { return 200, page }))
	items, err := Lookup(t.Context(), client, catalog.Anime{ID: "46859"}, "1")
	const watch = "https://www.youtube.com/watch?v=Otb12UI2HXQ"
	if err != nil || len(items) != 1 || items[0].Host != (editions.Host{Kind: "external", URL: watch}) || items[0].PageURL != watch {
		t.Fatalf("editions %+v, error %v", items, err)
	}
}

func TestListPagesThroughPublisherReleases(t *testing.T) {
	entries := releases["46859"]
	client := providerhttp.New(providertest.Client(func(r *http.Request) (int, string) {
		id := r.URL.Query().Get("v")
		return 200, youtubeVideo(id, "OK", channel, "asr")
	}))
	episodes, pages := listAll(t, client, catalog.Anime{ID: "46859"})
	if len(episodes) != len(entries) || pages != (len(entries)+listPageSize-1)/listPageSize {
		t.Fatalf("episodes %v over %d pages", episodes, pages)
	}
	for i, entry := range entries {
		if episodes[i] != entry.episode {
			t.Fatalf("episodes %v, want release order", episodes)
		}
	}
}

// listAll follows the cursors from the first page and returns the episodes in
// the order they were listed.
func listAll(t *testing.T, client *providerhttp.Client, anime catalog.Anime) (episodes []string, pages int) {
	t.Helper()
	cursor := ""
	for {
		page, err := List(t.Context(), client, anime, cursor)
		if err != nil || len(page.Editions) > listPageSize {
			t.Fatalf("cursor %q: %+v, error %v", cursor, page, err)
		}
		for _, e := range page.Editions {
			episodes = append(episodes, e.Episode)
		}
		pages++
		if page.Next == "" {
			return episodes, pages
		}
		cursor = page.Next
	}
}

func TestListRejectsCursorsItDidNotIssue(t *testing.T) {
	anime := catalog.Anime{ID: "46859"}
	for _, cursor := range []string{"0", "-2", "02", "x", "6", "8"} {
		if _, err := List(t.Context(), nil, anime, cursor); !errors.Is(err, providerhttp.ErrInvalidInput) {
			t.Errorf("cursor %q: %v", cursor, err)
		}
	}
}
