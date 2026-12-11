package playback

import (
	"regexp"

	"github.com/adelylria/animenow/backend/editions"
	"github.com/adelylria/animenow/backend/providers/trescat"
	"github.com/adelylria/animenow/backend/providers/youtube"
)

var (
	megaFile     = regexp.MustCompile(`^https://mega\.nz/(?:file|embed)/[A-Za-z0-9_-]{8}#[A-Za-z0-9_-]{43}$`)
	fansubsEmbed = regexp.MustCompile(`^https://anime\.fansubs\.cat/embed/[1-9][0-9]*$`)
	trescatVideo = regexp.MustCompile(`^https://www\.3cat\.cat/(?:3cat|tv3/sx3)/[a-z0-9-]+/video/[1-9][0-9]*/$`)
	youtubeVideo = regexp.MustCompile(`^https://www\.youtube\.com/watch\?v=[A-Za-z0-9_-]{11}$`)
)

// ExternalURL accepts only canonical episode links for the system browser.
func ExternalURL(address string) bool {
	return len(address) <= 1024 && (trescatVideo.MatchString(address) || youtubeVideo.MatchString(address))
}

func playable(e editions.Edition) bool {
	if e.ID == "" || !editions.ValidEpisode(e.Episode) {
		return false
	}
	if e.Audio != "es" && e.Audio != editions.LatinAmericanSpanish && e.Audio != "ca" && !(e.Audio == "ja" && (e.Language == "es" || e.Language == "ca")) {
		return false
	}
	switch e.Host.Kind {
	case "mega":
		return megaFile.MatchString(e.Host.URL)
	case "iframe":
		return fansubsEmbed.MatchString(e.Host.URL)
	case trescat.EmbedKind:
		return trescat.ValidEmbed(e)
	case youtube.EmbedKind:
		return youtube.ValidEmbed(e)
	case "external":
		return ExternalURL(e.Host.URL)
	default:
		// JKPlayerURL accepts only the kinds of JKAnime's own players.
		return e.Provider == string(providerJKAnime) && editions.JKPlayerURL(e.Host.Kind, e.Host.URL)
	}
}
