package catalog

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/htmlnode"
	"github.com/adelylria/animenow/backend/providers/jkanime/site"
	"golang.org/x/net/html"
)

// The publisher writes its Spanish labels with and without accents.
var unaccented = strings.NewReplacer("á", "a", "é", "e", "í", "i", "ó", "o", "ú", "u", "ü", "u", "ñ", "n")

// labelKey reads a label such as "Duración:" as "duracion".
func labelKey(text string) string {
	text = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(strings.ToLower(text)), ":"))
	return unaccented.Replace(text)
}

// The publisher's genres under the keys the interface translates. Its
// demographics are genres too. "latino" marks a dub rather than a genre.
var genreKeys = map[string]string{
	"accion": "action", "aventura": "adventure", "autos": "cars", "comedia": "comedy", "dementia": "dementia",
	"demonios": "demon", "misterio": "mystery", "drama": "drama", "ecchi": "ecchi", "fantasia": "fantasy",
	"juegos": "games", "hentai": "hentai", "historico": "historical", "terror": "horror", "nios": "kids",
	"magia": "magic", "artes-marciales": "martial-arts", "mecha": "mecha", "musica": "music", "parodia": "parody",
	"samurai": "samurai", "romance": "romance", "colegial": "school-life", "sci-fi": "science-fiction",
	"shoujo": "shoujo", "shoujo-ai": "shoujo-ai", "shounen": "shounen", "shounen-ai": "shounen-ai",
	"space": "space", "deportes": "sports", "super-poderes": "super-power", "vampiros": "vampire",
	"yaoi": "yaoi", "yuri": "yuri", "harem": "harem", "cosas-de-la-vida": "slice-of-life",
	"sobrenatural": "supernatural", "militar": "military", "policial": "police", "psicologico": "psychological",
	"thriller": "thriller", "seinen": "seinen", "josei": "josei", "isekai": "isekai",
}

var seasonKeys = map[string]string{"invierno": "winter", "primavera": "spring", "verano": "summer", "otono": "fall"}

var statusKeys = map[string]string{
	"concluido": "finished", "finalizado": "finished", "en emision": "current", "por estrenar": "upcoming",
}

var titleLanguages = map[string]string{"ingles": "en", "japones": "ja", "espanol": "es", "sinonimos": "synonyms"}

var relationKeys = map[string]string{
	"precuela": catalog.Prequel, "secuela": catalog.Sequel, "adicional": catalog.SideStory,
	"historia paralela": catalog.SideStory, "historia principal": catalog.ParentStory,
	"resumen": catalog.Summary, "historia completa": catalog.FullStory,
	"version alternativa": catalog.AlternativeVersion, "escenario alternativo": catalog.AlternativeSetting,
	"spin-off": catalog.SpinOff, "spin off": catalog.SpinOff, "personaje incluido": catalog.SharedCharacters,
}

// "1 hr 45 min" and "24 min per ep" both give the length of an episode.
var lengthPart = regexp.MustCompile(`(\d{1,3}) ?(hr|min)`)

// A related entry reads "Title (Format)".
var relatedTitle = regexp.MustCompile(`^(.+?) *\(([^()]+)\)$`)

type infoField func(info *catalog.SeriesInfo, item *html.Node, value string)

// The facts of the information card, by the key of their label.
var infoFields = map[string]infoField{
	"generos": func(info *catalog.SeriesInfo, item *html.Node, _ string) { info.Genres = linkedGenres(item) },
	"studios": func(info *catalog.SeriesInfo, item *html.Node, _ string) { info.Studios = linkTexts(item) },
	"temporada": func(info *catalog.SeriesInfo, _ *html.Node, value string) {
		info.Season, info.Year = broadcastSeason(value)
	},
	"demografia": func(info *catalog.SeriesInfo, item *html.Node, _ string) {
		if genres := linkedGenres(item); len(genres) > 0 {
			info.Demographic = genres[0].Key
		}
	},
	"episodios": func(info *catalog.SeriesInfo, _ *html.Node, value string) { info.Episodes = positive(value) },
	"duracion":  func(info *catalog.SeriesInfo, _ *html.Node, value string) { info.Minutes = episodeMinutes(value) },
	"emitido": func(info *catalog.SeriesInfo, _ *html.Node, value string) {
		if date := premiereDate(value); !date.IsZero() {
			info.Premiere = date.Format(time.DateOnly)
		}
	},
	"estado":     func(info *catalog.SeriesInfo, _ *html.Node, value string) { info.Status = statusKeys[labelKey(value)] },
	"puntuacion": func(info *catalog.SeriesInfo, _ *html.Node, value string) { info.Score = score(value) },
}

// Info reads the publisher's information card and alternative titles.
func (s SeriesPage) Info() catalog.SeriesInfo {
	info := catalog.SeriesInfo{URL: s.URL}
	for item := range s.Doc.Descendants() {
		if item.Data != "li" {
			continue
		}
		label := site.FirstElement(item, "span", "")
		if read := infoFields[labelKey(site.ElementText(label))]; read != nil {
			value, _ := strings.CutPrefix(site.ElementText(item), site.ElementText(label))
			read(&info, item, strings.ToLower(strings.TrimSpace(value)))
		}
	}
	info.Titles = s.alternateTitles()
	return info
}

func linkTexts(item *html.Node) []string {
	var texts []string
	for link := range item.Descendants() {
		if text := site.ElementText(link); link.Data == "a" && text != "" {
			texts = append(texts, text)
		}
	}
	return texts
}

// linkedGenres reads the genre links of an item under their keys.
func linkedGenres(item *html.Node) []catalog.Genre {
	var genres []catalog.Genre
	for link := range item.Descendants() {
		slug, ok := strings.CutPrefix(htmlnode.Attribute(link, "href"), site.Origin+"genero/")
		slug = strings.TrimSuffix(slug, "/")
		name := site.ElementText(link)
		if link.Data != "a" || !ok || name == "" || slug == "latino" {
			continue
		}
		genres = append(genres, catalog.Genre{Key: genreKeys[slug], Name: name})
	}
	return genres
}

// broadcastSeason reads "primavera 2017".
func broadcastSeason(value string) (string, int) {
	name, year, _ := strings.Cut(value, " ")
	season := seasonKeys[labelKey(name)]
	number, err := strconv.Atoi(year)
	if season == "" || err != nil || number < 1900 || number > 2200 {
		return "", 0
	}
	return season, number
}

func positive(value string) int {
	n, err := strconv.Atoi(value)
	if err != nil || n < 0 {
		return 0
	}
	return n
}

func episodeMinutes(value string) int {
	minutes := 0
	for _, part := range lengthPart.FindAllStringSubmatch(value, 2) {
		n, _ := strconv.Atoi(part[1])
		if part[2] == "hr" {
			n *= 60
		}
		minutes += n
	}
	return minutes
}

func score(value string) float64 {
	n, err := strconv.ParseFloat(value, 64)
	if err != nil || n <= 0 || n > 10 {
		return 0
	}
	return n
}

// alternateTitles reads the titles that follow each language label.
func (s SeriesPage) alternateTitles() []catalog.AlternateTitle {
	list := site.FirstElement(site.FirstElement(s.Doc, "div", "alternativost"), "div", "related_div")
	if list == nil {
		return nil
	}
	main := strings.ToLower(site.ElementText(site.FirstElement(site.FirstElement(s.Doc, "div", "anime_info"), "h3", "")))
	var titles []catalog.AlternateTitle
	for node := list.FirstChild; node != nil; node = node.NextSibling {
		if node.Type == html.ElementNode && node.Data == "b" {
			titles = append(titles, catalog.AlternateTitle{Language: titleLanguage(site.ElementText(node))})
		} else if len(titles) > 0 {
			last := &titles[len(titles)-1]
			last.Title = strings.Join(strings.Fields(last.Title+" "+nodeText(node)), " ")
		}
	}
	return slices.DeleteFunc(titles, func(title catalog.AlternateTitle) bool {
		return title.Title == "" || strings.ToLower(title.Title) == main
	})
}

func titleLanguage(label string) string {
	if language := titleLanguages[labelKey(label)]; language != "" {
		return language
	}
	return label
}

// nodeText is the text of a node and of its descendants.
func nodeText(node *html.Node) string {
	if node.Type == html.TextNode {
		return node.Data
	}
	return htmlnode.TextContent(node)
}

// Related reads the entries listed under "Temporadas y relacionados", each
// under the relation heading above it.
func (s SeriesPage) Related() []catalog.RelatedSeries {
	entries := []catalog.RelatedSeries{}
	heading := relatedHeading(s.Doc)
	if heading == nil {
		return entries
	}
	relation := catalog.OtherRelation
	seen := map[string]bool{catalog.JKAnimeID(s.Slug): true}
	for node := heading.NextSibling; node != nil; node = node.NextSibling {
		switch {
		case node.Type != html.ElementNode:
		case node.Data == "h5":
			relation = catalog.Relation(relationKeys[labelKey(site.ElementText(node))])
		case node.Data == "a":
			if entry, ok := relatedEntry(node, relation); ok && !seen[entry.ID] {
				seen[entry.ID] = true
				entries = append(entries, entry)
			}
		}
	}
	return entries
}

func relatedHeading(doc *html.Node) *html.Node {
	for node := range doc.Descendants() {
		if node.Data == "h3" && labelKey(site.ElementText(node)) == "temporadas y relacionados" {
			return node
		}
	}
	return nil
}

// relatedEntry reads a link to another series.
func relatedEntry(link *html.Node, relation string) (catalog.RelatedSeries, bool) {
	slug, number := site.SeriesLink(link)
	title := site.ElementText(link)
	if slug == "" || number != "" || title == "" {
		return catalog.RelatedSeries{}, false
	}
	entry := catalog.RelatedSeries{Relation: relation, ID: catalog.JKAnimeID(slug), Title: title}
	if parts := relatedTitle.FindStringSubmatch(title); parts != nil {
		entry.Title, entry.Format = parts[1], publisherFormat(strings.ToLower(strings.TrimSpace(parts[2])))
	}
	return entry, true
}
