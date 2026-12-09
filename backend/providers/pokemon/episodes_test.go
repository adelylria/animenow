package pokemon

import (
	"errors"
	"net/http"
	"testing"

	"github.com/adelylria/animenow/backend/catalog"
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
	if err != nil || len(page.Editions) != 1 || page.Next != "" {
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
	if _, err := List(t.Context(), nil, anime, "2"); !errors.Is(err, providerhttp.ErrInvalidInput) {
		t.Errorf("invalid cursor: %v", err)
	}
}
