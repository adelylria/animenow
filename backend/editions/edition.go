// Package editions imports public episode listings without depending on the desktop UI.
package editions

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/url"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Host identifies a playable copy. A MEGA URL contains a secret fragment.
type Host struct {
	Kind string `json:"kind"`
	URL  string `json:"url"`
}

// Edition links a catalog episode to its translation, publisher and playable copy.
type Edition struct {
	ID           string `json:"id"`
	SeriesID     string `json:"seriesId"`
	Series       string `json:"series"`
	Episode      string `json:"episode"`
	EpisodeTitle string `json:"episodeTitle,omitempty"`
	Language     string `json:"language"` // Subtitle language.
	Audio        string `json:"audio"`
	Provider     string `json:"provider"`
	Group        string `json:"group"`
	PageURL      string `json:"pageUrl"`
	Host         Host   `json:"host"`
}

// ListPage contains a slice of a provider's published editions and its continuation.
type ListPage struct {
	Editions      []Edition
	Next          string
	SeriesMissing bool // The provider did not find a matching series.
}

var (
	episodeNumber = regexp.MustCompile(`^(0|[1-9][0-9]{0,5})([.][0-9]{1,3})?$`)
	megaPath      = regexp.MustCompile(`^/(?:embed|file)/([a-zA-Z0-9_-]{8})$`)
	fileID        = regexp.MustCompile(`^[1-9][0-9]{0,11}$`)
)

func seriesSlug(title string) string {
	slug := Slug(title)
	// Preserve the identifier used by existing library entries.
	if slug == "black-clover-tv" {
		return "black-clover"
	}
	return slug
}

// Slug normalizes a provider title for exact comparisons and URL paths.
func Slug(title string) string {
	var out strings.Builder
	separator := false
	for _, r := range strings.ToLower(title) {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			separator = true
			continue
		}
		if separator && out.Len() != 0 {
			out.WriteByte('-')
		}
		out.WriteRune(r)
		separator = false
	}
	return out.String()
}

func ValidEpisode(number string) bool { return episodeNumber.MatchString(number) }

// WithCopyID preserves playback progress for a particular public copy.
func (e Edition) WithCopyID(copyID string) Edition {
	identity := strings.Join([]string{e.Provider, e.SeriesID, e.Episode, e.Language, e.Host.Kind, copyID}, "\x00")
	hash := sha256.Sum256([]byte(identity))
	e.ID = hex.EncodeToString(hash[:16])
	return e
}

func parseMEGA(raw string) (Host, string, error) {
	invalid := errors.New("se necesita un enlace público de archivo de mega.nz con su clave completa")
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host != "mega.nz" || u.User != nil ||
		u.ForceQuery || u.RawQuery != "" || strings.Contains(raw, "%") {
		return Host{}, "", invalid
	}
	path := megaPath.FindStringSubmatch(u.Path)
	decoded, err := base64.RawURLEncoding.Strict().DecodeString(u.Fragment)
	if path == nil || err != nil || len(decoded) != 32 || len(u.Fragment) != 43 {
		return Host{}, "", invalid
	}
	return Host{Kind: "mega", URL: "https://mega.nz/file/" + path[1] + "#" + u.Fragment}, path[1], nil
}

// Manual records a user-supplied Japanese-audio edition with explicitly selected subtitles.
func Manual(series, episode, language, rawURL string) (Edition, error) {
	series = strings.Join(strings.Fields(series), " ")
	slug := seriesSlug(series)
	if slug == "" || utf8.RuneCountInString(series) > 160 {
		return Edition{}, errors.New("indica el nombre de la serie (hasta 160 caracteres)")
	}
	episode = strings.ReplaceAll(strings.TrimSpace(episode), ",", ".")
	if !episodeNumber.MatchString(episode) {
		return Edition{}, errors.New("indica un número de episodio válido")
	}
	if language != "es" && language != "ca" {
		return Edition{}, errors.New("selecciona subtítulos en español o catalán")
	}
	host, id, err := parseMEGA(rawURL)
	if err != nil {
		return Edition{}, err
	}
	return Edition{Provider: "manual", SeriesID: slug, Series: series, Episode: episode,
		Audio: "ja", Language: language, Host: host}.WithCopyID(id), nil
}

const fansubsOrigin = "https://anime.fansubs.cat"
const fansubsPath = "/one-piece/yohoho-scanlation"

func yohohoEdition(number, id string) Edition {
	return Edition{
		Provider: "fansubscat", Group: "Yohoho Scanlation", PageURL: fansubsOrigin + fansubsPath + "?f=" + id,
		SeriesID: "one-piece", Series: "One Piece", Episode: number, Audio: "ja", Language: "ca",
		Host: Host{Kind: "iframe", URL: fansubsOrigin + "/embed/" + id},
	}.WithCopyID(id)
}
