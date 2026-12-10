// Package pokemon verifies full episodes published by Pokémon's Spanish distributor.
package pokemon

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/editions"
	"github.com/adelylria/animenow/backend/providerhttp"
	"github.com/adelylria/animenow/backend/providers/youtube"
	"golang.org/x/net/html"
)

// These are publisher references, not an availability list. The localised channel
// has also published trailers and English audio with Spanish subtitles.
type release struct {
	episode, videoID string
}

// Keys are Kitsu IDs and episodes follow Kitsu's Japanese numbering, so a
// season premiere can have a high number (Johto starts at 119, for example).
var releases = map[string][]release{
	"486": { // Pocket Monsters (1997)
		{"1", "4gVnBT0t8hQ"},
		{"119", "Dmv0KSonIS8"}, // Johto: "No toquéis a ese Dile"
	},
	"1405":  {{"1", "vb_y54sM9vs"}}, // Diamond & Pearl
	"5605":  {{"1", "n8J9sBhAeZA"}}, // Best Wishes! (Black & White)
	"7850":  {{"1", "eRXbeo17tSM"}}, // XY
	"12533": {{"1", "WS6Yt1NEtBA"}}, // Sun & Moon
	"42534": {{"1", "JhUqf_fhgeA"}}, // Pocket Monsters (2019), Journeys
	"46859": { // Pocket Monsters (2023), Horizons
		{"1", "Otb12UI2HXQ"}, {"2", "bjHevkZCGOM"},
		{"46", "c-OZpsrzzNE"}, {"47", "ZFGjR4UW3iA"}, // The Search for Laqua
		{"90", "8SvstsdG5yo"}, {"91", "cUonXuXxGCI"}, // Rising Hope
	},
}

const channel = "UCp6YQGlRtUGKGJPxX-en6mw" // PokemonOficialES

type playerInfo struct {
	PlayabilityStatus struct{ Status string }
	VideoDetails      struct {
		VideoID, ChannelID, Title string
		IsLiveContent             bool
	}
	Captions struct {
		PlayerCaptionsTracklistRenderer struct {
			CaptionTracks []struct{ LanguageCode, Kind, VssID string }
			AudioTracks   []struct{ CaptionTrackIndices []int }
		}
	}
}

func (p playerInfo) spanishDub(videoID string) bool {
	if p.PlayabilityStatus.Status != "OK" || p.VideoDetails.VideoID != videoID ||
		p.VideoDetails.ChannelID != channel || p.VideoDetails.IsLiveContent {
		return false
	}
	cc := p.Captions.PlayerCaptionsTracklistRenderer
	// Speech recognition on the sole audio track corroborates the language
	// spoken in this edition. Translated and editorial captions cannot do that.
	if len(cc.AudioTracks) != 1 {
		return false
	}
	for _, i := range cc.AudioTracks[0].CaptionTrackIndices {
		if i >= 0 && i < len(cc.CaptionTracks) {
			track := cc.CaptionTracks[i]
			if track.LanguageCode == "es" && track.Kind == "asr" && track.VssID == "a.es" {
				return true
			}
		}
	}
	return false
}

func Lookup(ctx context.Context, client *providerhttp.Client, anime catalog.Anime, episode string) ([]editions.Edition, error) {
	for _, entry := range releases[anime.ID] {
		if entry.episode == episode {
			return entry.verify(ctx, client, anime)
		}
	}
	return nil, nil
}

// listPageSize bounds the watch pages (over 1 MB each) checked per request.
const listPageSize = 2

// List checks the publisher references for this adaptation, in episode order.
// The cursor is the index of the first reference on the page.
func List(ctx context.Context, client *providerhttp.Client, anime catalog.Anime, cursor string) (editions.ListPage, error) {
	entries := releases[anime.ID]
	start, err := listStart(cursor, len(entries))
	if err != nil {
		return editions.ListPage{}, err
	}
	end := min(start+listPageSize, len(entries))
	result := editions.ListPage{}
	if end < len(entries) {
		result.Next = strconv.Itoa(end)
	}
	var firstErr error
	for _, entry := range entries[start:end] {
		items, err := entry.verify(ctx, client, anime)
		if err != nil && !errors.Is(err, providerhttp.ErrNotFound) {
			if firstErr == nil {
				firstErr = err
			}
			if ctx.Err() != nil || errors.Is(err, providerhttp.ErrRateLimited) {
				break
			}
		}
		result.Editions = append(result.Editions, items...)
	}
	return result, firstErr
}

// listStart accepts only the cursors List hands out: the start of a later page.
func listStart(cursor string, count int) (int, error) {
	if cursor == "" {
		return 0, nil
	}
	n, err := strconv.Atoi(cursor)
	if err != nil || strconv.Itoa(n) != cursor || n <= 0 || n >= count || n%listPageSize != 0 {
		return 0, providerhttp.ErrInvalidInput
	}
	return n, nil
}

func (entry release) verify(ctx context.Context, client *providerhttp.Client, anime catalog.Anime) ([]editions.Edition, error) {
	page := youtube.WatchPrefix + entry.videoID
	doc, err := client.GetHTML(ctx, page+"&hl=es", 5*time.Minute)
	if err != nil {
		return nil, err
	}
	for n := range doc.Descendants() {
		if n.Type != html.ElementNode || n.Data != "script" || n.FirstChild == nil {
			continue
		}
		_, data, ok := strings.Cut(n.FirstChild.Data, "var ytInitialPlayerResponse = ")
		if !ok {
			continue
		}
		var player playerInfo
		if err := json.NewDecoder(strings.NewReader(data)).Decode(&player); err != nil {
			return nil, providerhttp.ErrUnavailable
		}
		if !player.spanishDub(entry.videoID) {
			return nil, nil
		}
		// The episodes stay on YouTube. Although the player response reports
		// playableInEmbed, the publisher restricts embedding to its own sites:
		// in the app the embedded player fails with error 150 (checked 2026-12-10).
		return []editions.Edition{{
			ID: "pokemon-" + entry.videoID, SeriesID: anime.ID, Series: anime.Title, Episode: entry.episode,
			EpisodeTitle: player.VideoDetails.Title, Provider: "Pokémon España", Audio: "es", PageURL: page,
			Host: editions.Host{Kind: "external", URL: page},
		}}, nil
	}
	return nil, providerhttp.ErrUnavailable
}
