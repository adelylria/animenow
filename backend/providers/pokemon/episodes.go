// Package pokemon verifies full episodes published by Pokémon's Spanish distributor.
package pokemon

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/editions"
	"github.com/adelylria/animenow/backend/providerhttp"
	"golang.org/x/net/html"
)

// These are publisher references, not an availability list. The localised channel
// has also published trailers and English audio with Spanish subtitles.
type release struct {
	episode, videoID string
}

var releases = map[string][]release{
	"486":   {{"1", "4gVnBT0t8hQ"}},                       // Pocket Monsters (1997)
	"46859": {{"1", "Otb12UI2HXQ"}, {"2", "bjHevkZCGOM"}}, // Pocket Monsters (2023)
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

// List checks the publisher references for this adaptation, in episode order.
// The only supported releases currently contain one or two videos.
func List(ctx context.Context, client *providerhttp.Client, anime catalog.Anime, cursor string) (editions.ListPage, error) {
	if cursor != "" {
		return editions.ListPage{}, providerhttp.ErrInvalidInput
	}
	result := editions.ListPage{}
	var firstErr error
	for _, entry := range releases[anime.ID] {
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

func (entry release) verify(ctx context.Context, client *providerhttp.Client, anime catalog.Anime) ([]editions.Edition, error) {
	page := "https://www.youtube.com/watch?v=" + entry.videoID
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
		return []editions.Edition{{
			ID: "pokemon-" + entry.videoID, SeriesID: anime.ID, Series: anime.Title, Episode: entry.episode,
			EpisodeTitle: player.VideoDetails.Title, Provider: "Pokémon España", Audio: "es", PageURL: page,
			Host: editions.Host{Kind: "external", URL: page},
		}}, nil
	}
	return nil, providerhttp.ErrUnavailable
}
