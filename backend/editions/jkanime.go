package editions

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/adelylria/animenow/backend/htmlnode"
	"golang.org/x/net/html"
)

// The selector populates its buttons from a literal JSON array in the episode HTML.
// Read the same data without loading or executing provider scripts.
var serverAssignment = regexp.MustCompile(`(?m)^\s*(?:var|let|const)\s+servers\s*=\s*`)

type jkServer struct {
	Server string      `json:"server"`
	Lang   json.Number `json:"lang"`
	Remote string      `json:"remote"`
}

type jkListing struct {
	title     string
	languages map[string]string
	servers   []jkServer
	players   jkPlayers
}

func jkEdition(slug, title, number string, host Host, id string) Edition {
	return Edition{
		Provider: "jkanime", PageURL: "https://jkanime.net/" + slug + "/" + number + "/",
		SeriesID: seriesSlug(slug), Series: title, Episode: number, Audio: "ja", Language: "es", Host: host,
	}.WithCopyID(id)
}

func parseJK(page *url.URL, doc *html.Node) ([]Edition, error) {
	parts := jkPath.FindStringSubmatch(page.Path)
	slug, number := parts[1], parts[2]
	listing, err := readJKListing(doc, slug, number)
	if err != nil {
		return nil, err
	}
	if listing.title == "" {
		return nil, errors.New("JKAnime no identificó la serie y el capítulo solicitados")
	}
	if listing.title == "Black Clover (TV)" && slug == "black-clover-tv" {
		listing.title = "Black Clover"
	}
	if !listing.hasJapaneseSubtitles() {
		return nil, errors.New("la ficha no identifica una edición japonesa con subtítulos españoles")
	}
	editions := listing.megaEditions(slug, number, false)
	if len(editions) == 0 {
		return nil, errors.New("el selector de la edición japonesa subtitulada en español no ofrece un enlace público válido de MEGA. Puedes elegir otra edición o añadir un enlace manual")
	}
	return editions, nil
}

func (l *jkListing) hasJapaneseSubtitles() bool {
	for _, audio := range l.languages {
		if audio == "ja" {
			return true
		}
	}
	return false
}

func readJKListing(doc *html.Node, slug, number string) (jkListing, error) {
	listing := jkListing{languages: make(map[string]string)}
	for n := range doc.Descendants() {
		switch n.Data {
		case "a":
			listing.players.readControl(n)
		case "div":
			if htmlnode.Attribute(n, "id") == "marcar_visto" && htmlnode.Attribute(n, "data-anime") == slug &&
				htmlnode.Attribute(n, "data-numero") == number {
				listing.title = htmlnode.Attribute(n, "data-title")
			}
		case "select":
			if htmlnode.Attribute(n, "id") == "deflang" {
				listing.readLanguages(n)
			}
		case "script":
			source := htmlnode.TextContent(n)
			listing.players.readFrames(source)
			rows, err := readJKServers(source)
			if err != nil {
				return jkListing{}, err
			}
			listing.servers = append(listing.servers, rows...)
		}
	}
	return listing, nil
}

func (l *jkListing) readLanguages(selectNode *html.Node) {
	for option := range selectNode.Descendants() {
		if option.Data == "option" {
			label := htmlnode.TextContent(option)
			switch {
			case spanishSubtitleLabel(label):
				l.languages[htmlnode.Attribute(option, "value")] = "ja"
			default:
				if audio := spanishDubAudio(label); audio != "" {
					l.languages[htmlnode.Attribute(option, "value")] = audio
				}
			}
		}
	}
}

func readJKServers(source string) ([]jkServer, error) {
	start := serverAssignment.FindStringIndex(source)
	if start == nil {
		return nil, nil
	}
	var rows []jkServer
	if err := json.NewDecoder(strings.NewReader(source[start[1]:])).Decode(&rows); err != nil {
		return nil, errors.New("JKAnime ha cambiado el formato de su selector de servidores")
	}
	return rows, nil
}

// JKEpisodeEditions reads the episode identity, the page's audio/subtitle selector
// and its published player controls together. A nonempty expectedTitle also
// checks a cross-catalog match. JKAnime's own links identify episodes by slug and number.
func JKEpisodeEditions(doc *html.Node, expectedTitle, slug, number string) ([]Edition, error) {
	listing, err := readJKListing(doc, slug, number)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(listing.title) == "" {
		return nil, nil
	}
	if expectedTitle != "" {
		if Slug(strings.TrimSuffix(listing.title, " (TV)")) != Slug(strings.TrimSuffix(expectedTitle, " (TV)")) {
			return nil, nil
		}
		listing.title = expectedTitle
	}
	items := listing.megaEditions(slug, number, true)
	return append(items, listing.playerEditions(slug, number)...), nil
}

func (l *jkListing) megaEditions(slug, number string, allowDubs bool) []Edition {
	positions := map[string]int{}
	var result []Edition
	for _, row := range l.servers {
		audio := l.languages[row.Lang.String()]
		if !strings.EqualFold(row.Server, "mega") || audio == "" || (!allowDubs && audio != "ja") {
			continue
		}
		host, id, err := row.megaHost()
		if err != nil {
			continue
		}
		if index, exists := positions[id]; exists {
			// A single MEGA file cannot identify two independently selected
			// tracks. Withhold it if the publisher labels it inconsistently.
			if result[index].Audio != audio || result[index].Host.URL != host.URL {
				result[index].ID = ""
			}
			continue
		}
		item := jkEdition(slug, l.title, number, host, id)
		if audio != "ja" {
			item.Audio, item.Language = audio, ""
			item = item.WithCopyID(id)
		}
		positions[id] = len(result)
		result = append(result, item)
	}
	return slices.DeleteFunc(result, func(item Edition) bool { return item.ID == "" })
}

func (s jkServer) megaHost() (Host, string, error) {
	raw, err := base64.StdEncoding.DecodeString(s.Remote)
	if err != nil {
		return Host{}, "", err
	}
	return parseMEGA(string(raw))
}

// LatinAmericanSpanish is the BCP 47 tag for Latin American Spanish audio.
// Plain "es" stays reserved for Spain's Castilian dubs.
const LatinAmericanSpanish = "es-419"

// spanishDubAudio tells Castilian dubs apart from Latin American ones, which
// JKAnime offers in the same language selector.
func spanishDubAudio(label string) string {
	label = strings.NewReplacer("ñ", "n", ".", " ").Replace(strings.ToLower(label))
	switch strings.Join(strings.Fields(label), " ") {
	case "castellano", "espanol de espana", "espanol castellano":
		return "es"
	case "espanol latino", "latino":
		return LatinAmericanSpanish
	}
	return ""
}

func spanishSubtitleLabel(label string) bool {
	label = strings.NewReplacer("é", "e", "ñ", "n", ".", " ").Replace(strings.ToLower(label))
	switch strings.Join(strings.Fields(label), " ") {
	case "japones sub espanol", "japones subtitulado en espanol", "japones subtitulado espanol":
		return true
	default:
		return false
	}
}
