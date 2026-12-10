// Package youtube resolves the official YouTube player for editions that a
// verified publisher channel uploaded.
package youtube

import (
	"context"
	"encoding/xml"
	"io"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/adelylria/animenow/backend/editions"
	"github.com/adelylria/animenow/backend/providerhttp"
)

const (
	EmbedKind = "youtube-embed"
	// SX3EditionPrefix identifies SX3 uploads matched to a 3Cat episode.
	SX3EditionPrefix = "3cat-youtube-"
	origin           = "https://www.youtube.com"
	WatchPrefix      = origin + "/watch?v="
	playerPrefix     = origin + "/embed/"
)

// channel ties the editions of one provider to the YouTube account that
// publishes them. Only dubbed editions without subtitles are supported.
// Before adding a channel, play one of its videos in the app: Pokémon España
// reports playableInEmbed and passes oEmbed, yet its player refuses the app
// with error 150 because the owner limits embedding to chosen sites.
type channel struct {
	prefix, provider, audio, author string
}

var channels = []channel{
	{SX3EditionPrefix, "3cat", "ca", origin + "/@SomSX3_"},
}

var videoID = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)

func editionVideo(e editions.Edition) (channel, string) {
	for _, c := range channels {
		id, ok := strings.CutPrefix(e.ID, c.prefix)
		if ok && videoID.MatchString(id) && e.PageURL == WatchPrefix+id &&
			e.Provider == c.provider && e.Audio == c.audio && e.Language == "" {
			return c, id
		}
	}
	return channel{}, ""
}

func editionVideoID(e editions.Edition) string {
	_, id := editionVideo(e)
	return id
}

// ValidEmbed checks the canonical host URL against the original video and edition.
func ValidEmbed(e editions.Edition) bool {
	id := editionVideoID(e)
	return id != "" && e.Host.Kind == EmbedKind && e.Host.URL == playerPrefix+id
}

// WithOfficialPlayer promotes a verified external watch page when YouTube
// offers its matching iframe and identifies the expected channel as the
// owner. Failed lookups keep the external option. The parent context can cancel an in-flight lookup.
func WithOfficialPlayer(ctx context.Context, client *providerhttp.Client, e editions.Edition) (editions.Edition, error) {
	if err := ctx.Err(); err != nil {
		return editions.Edition{}, err
	}
	owner, id := editionVideo(e)
	if id == "" || e.Host.Kind != "external" || e.Host.URL != e.PageURL {
		return e, nil
	}
	var response struct {
		Type      string
		AuthorURL string `json:"author_url"`
		HTML      string
	}
	lookup, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	address := origin + "/oembed?format=json&url=" + url.QueryEscape(e.PageURL)
	err := client.GetJSON(lookup, address, 5*time.Minute, &response)
	if canceled := ctx.Err(); canceled != nil {
		return editions.Edition{}, canceled
	}
	if err != nil || response.Type != "video" || response.AuthorURL != owner.author || !offersVideo(response.HTML, id) {
		return e, nil
	}
	e.Host = editions.Host{Kind: EmbedKind, URL: playerPrefix + id}
	return e, nil
}

func offersVideo(markup, id string) bool {
	if len(markup) > 4096 {
		return false
	}
	// oEmbed publishes a single empty iframe. Accept HTML boolean attributes
	// (allowfullscreen), while retaining duplicate attributes for validation.
	tokens := xml.NewDecoder(strings.NewReader(strings.TrimSpace(markup)))
	tokens.Strict = false
	opening, err := tokens.Token()
	frame, ok := opening.(xml.StartElement)
	if err != nil || !ok || frame.Name != (xml.Name{Local: "iframe"}) {
		return false
	}
	var src string
	for _, attribute := range frame.Attr {
		switch strings.ToLower(attribute.Name.Local) {
		case "srcdoc":
			return false
		case "src":
			if src != "" || attribute.Value == "" || attribute.Name.Space != "" {
				return false
			}
			src = attribute.Value
		}
	}
	if src != playerPrefix+id && src != playerPrefix+id+"?feature=oembed" {
		return false
	}
	closing, err := tokens.Token()
	if err != nil || closing != (xml.EndElement{Name: frame.Name}) {
		return false
	}
	_, err = tokens.Token()
	return err == io.EOF
}
