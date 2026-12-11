// Package catalog resolves JKAnime series and their metadata.
package catalog

import (
	"context"
	"errors"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/editions"
	"github.com/adelylria/animenow/backend/htmlnode"
	"github.com/adelylria/animenow/backend/providerhttp"
	"github.com/adelylria/animenow/backend/providers/jkanime/site"
	"golang.org/x/net/html"
)

// SeriesPage carries the matched publisher page and any episode range for the catalog entry.
type SeriesPage struct {
	Doc       *html.Node
	URL, Slug string
	// ExpectedTitle lets playback confirm that the episode belongs to the matched series.
	ExpectedTitle string
	Episodes      EpisodeRange
}

// Open resolves the publisher series for a catalog entry.
func Open(ctx context.Context, client *providerhttp.Client, anime catalog.Anime) (SeriesPage, error) {
	if slug, ok := catalog.JKAnimeSlug(anime.ID); ok {
		return scheduledSeries(ctx, client, slug)
	}
	if strings.Contains(anime.ID, ":") {
		return SeriesPage{}, catalog.ErrInvalidInput
	}
	if part, verified := catalogSeasonPart(anime); part.slug != "" || verified {
		series, err := part.open(ctx, client)
		if verified || err != nil || series.Doc != nil {
			return series, err
		}
	}
	return openCatalogSeries(ctx, client, anime)
}

func openCatalogSeries(ctx context.Context, client *providerhttp.Client, anime catalog.Anime) (SeriesPage, error) {
	candidates := seriesCandidates(anime)
	start, err := time.Parse(time.DateOnly, anime.StartDate)
	if len(candidates) == 0 || err != nil {
		return SeriesPage{}, nil
	}
	lookup := &seriesLookup{client: client, anime: anime, start: start, keys: animeTitleKeys(anime, start.Format("2006"))}
	scheduled := scheduleCandidate(ctx, client, anime, lookup.keys)
	if series, done, err := lookup.verify(ctx, scheduled, candidates[0]); done {
		return series, err
	}
	// Most titles still use the ordinary slug. The shared directory can list
	// the others under a different name or in an adjacent season. Series that
	// have not premiered have no episodes to match yet.
	released := anime.Status == "finished" || anime.Status == "current"
	if scheduled == "" && released {
		for _, q := range directoryQuarters(start) {
			if series, done, err := lookup.verify(ctx, lookup.directoryHint(ctx, q)); done {
				return series, err
			}
		}
	}
	if series, done, err := lookup.verify(ctx, candidates[1:]...); done {
		return series, err
	}
	return SeriesPage{}, lookup.directoryErr
}

// seriesLookup verifies the candidate slugs of one catalog entry and requests
// each series page at most once.
type seriesLookup struct {
	client *providerhttp.Client
	anime  catalog.Anime
	start  time.Time
	keys   titleKeys
	tried  []string
	// A failed directory request is reported only when no candidate matches.
	directoryErr error
}

// verify returns the first candidate that matches. done reports whether the
// lookup has a result: a matching series or an error.
func (l *seriesLookup) verify(ctx context.Context, candidates ...string) (series SeriesPage, done bool, err error) {
	for _, candidate := range candidates {
		if candidate == "" || slices.Contains(l.tried, candidate) {
			continue
		}
		l.tried = append(l.tried, candidate)
		series, err = fetchMatchingSeries(ctx, l.client, candidate, l.anime, l.start, l.keys)
		if err != nil || series.Doc != nil {
			return series, true, err
		}
	}
	return SeriesPage{}, false, nil
}

func (l *seriesLookup) directoryHint(ctx context.Context, q quarter) string {
	hint, err := directoryCandidate(ctx, l.client, l.anime, q, l.keys)
	if err != nil && !errors.Is(err, providerhttp.ErrNotFound) && l.directoryErr == nil {
		l.directoryErr = err
	}
	return hint
}

func fetchMatchingSeries(ctx context.Context, client *providerhttp.Client, slug string, anime catalog.Anime, start time.Time, keys titleKeys) (SeriesPage, error) {
	series, err := fetchSeries(ctx, client, slug)
	if errors.Is(err, providerhttp.ErrNotFound) {
		return SeriesPage{}, nil
	}
	if err != nil {
		return SeriesPage{}, err
	}
	if title := series.matchingTitle(anime, start, keys); title != "" {
		series.ExpectedTitle = title
		return series, nil
	}
	return SeriesPage{}, nil
}

// Titles are compared without apostrophes or the Latin diacritics that either
// catalog may omit.
var titleMarks = strings.NewReplacer(
	"'", "", "’", "", "ʼ", "", "×", " x ",
	"á", "a", "à", "a", "â", "a", "ä", "a", "ã", "a", "ā", "a",
	"é", "e", "è", "e", "ê", "e", "ë", "e", "ē", "e",
	"í", "i", "ì", "i", "î", "i", "ï", "i", "ī", "i",
	"ó", "o", "ò", "o", "ô", "o", "ö", "o", "õ", "o", "ō", "o",
	"ú", "u", "ù", "u", "û", "u", "ü", "u", "ū", "u",
	"ñ", "n", "ç", "c",
)

func matchSlug(title string) string {
	return editions.Slug(titleMarks.Replace(strings.ToLower(title)))
}

// seriesCandidates lists the slugs that JKAnime may derive from the title.
// Its slugs are ASCII and usually drop apostrophes, so that spelling comes
// first. The publisher also accepts accented addresses, but a page reached
// that way would carry a slug that its episodes do not use.
func seriesCandidates(anime catalog.Anime) []string {
	slug := matchSlug(anime.Title)
	if slug == "" {
		return nil
	}
	candidates := []string{slug}
	if literal := editions.Slug(anime.Title); literal != slug && isASCII(literal) {
		candidates = append(candidates, literal)
	}
	if strings.EqualFold(anime.Format, "tv") {
		for _, candidate := range candidates {
			// A candidate may already end with the publisher's TV suffix.
			if !strings.HasSuffix(candidate, "-tv") && !slices.Contains(candidates, candidate+"-tv") {
				candidates = append(candidates, candidate+"-tv")
			}
		}
	}
	return candidates
}

func isASCII(text string) bool {
	return !strings.ContainsFunc(text, func(r rune) bool { return r > unicode.MaxASCII })
}

func fetchSeries(ctx context.Context, client *providerhttp.Client, slug string) (SeriesPage, error) {
	address := site.Origin + url.PathEscape(slug) + "/"
	doc, err := client.GetHTML(ctx, address, 6*time.Hour)
	return SeriesPage{Doc: doc, URL: address, Slug: slug}, err
}

var emission = regexp.MustCompile(`\b(\d{1,2}) de ([a-z]+) de (\d{4})\b`)
var months = []string{"enero", "febrero", "marzo", "abril", "mayo", "junio", "julio", "agosto", "septiembre", "octubre", "noviembre", "diciembre"}

// The title identifies the series and the premiere confirms it. The weaker
// the title evidence, the closer the two catalogs must date the premiere.
func (e titleEvidence) premiereWindow() time.Duration {
	const day = 24 * time.Hour
	switch e {
	case sameTitle:
		// Postponed broadcasts, early screenings and later releases abroad
		// keep their title. Remakes and yearly sequels fall outside.
		return 180 * day
	case knownTitle:
		// Streaming can precede the broadcast, and the publisher can date an
		// airing series from the start of its season.
		return 30 * day
	default:
		// Time zones can place one premiere on adjacent days.
		return day
	}
}

func (s SeriesPage) matchingTitle(anime catalog.Anime, start time.Time, keys titleKeys) string {
	title, evidence := s.confirmedTitle(keys)
	if evidence == noTitle {
		return ""
	}
	format := strings.ToLower(anime.Format)
	match := s.matchDetails(format, start)
	if match.hasFormat && match.dated && match.gap <= evidence.premiereWindow() &&
		(evidence != partialTitle || match.sameCount(anime)) {
		return title
	}
	if singleEpisodeFilm(anime, format) && titleKey(title, keys.year) == keys.exact[0] &&
		match.dated && match.gap == 0 && match.streaming && match.singleEpisode {
		return title
	}
	return ""
}

type seriesMatch struct {
	hasFormat, streaming, singleEpisode bool
	// gap is the shortest distance between the two premieres, once dated.
	dated    bool
	gap      time.Duration
	episodes int
}

func (s SeriesPage) matchDetails(format string, start time.Time) seriesMatch {
	var match seriesMatch
	for n := range s.Doc.Descendants() {
		if n.Data != "li" {
			continue
		}
		text := strings.ToLower(htmlnode.TextContent(n))
		if htmlnode.Attribute(n, "rel") == "tipo" {
			match.hasFormat = match.hasFormat || matchesFormat(text, format)
			match.streaming = match.streaming || publisherFormat(text) == "ona"
		}
		if strings.HasPrefix(text, "emitido:") {
			match.addPremiere(premiereDate(text), start)
		}
		if value, found := strings.CutPrefix(text, "episodios:"); found {
			match.addEpisodes(strings.TrimSpace(value))
		}
	}
	return match
}

func (m *seriesMatch) addPremiere(date, start time.Time) {
	if date.IsZero() {
		return
	}
	if gap := date.Sub(start).Abs(); !m.dated || gap < m.gap {
		m.dated, m.gap = true, gap
	}
}

func (m *seriesMatch) addEpisodes(value string) {
	m.singleEpisode = m.singleEpisode || value == "1"
	if count, err := strconv.Atoi(value); err == nil && count > 0 && m.episodes == 0 {
		m.episodes = count
	}
}

// sameCount compares a finished series when both catalogs know its length.
func (m seriesMatch) sameCount(anime catalog.Anime) bool {
	return anime.Status != "finished" || anime.EpisodeCount <= 0 || m.episodes == 0 || m.episodes == anime.EpisodeCount
}

func singleEpisodeFilm(anime catalog.Anime, format string) bool {
	// A feature released on streaming can be listed as a one-episode ONA.
	return anime.Status == "finished" && format == "movie" && anime.EpisodeCount == 1
}

// confirmedTitle returns the publisher's title when the page names the
// catalog entry, with the strength of that evidence.
func (s SeriesPage) confirmedTitle(keys titleKeys) (string, titleEvidence) {
	info := site.FirstElement(s.Doc, "div", "anime_info")
	title := site.ElementText(site.FirstElement(info, "h3", ""))
	primary := titleKey(title, keys.year)
	if primary == "" {
		return "", noTitle
	}
	names := []string{title}
	aliasKnown := false
	for child := info.FirstChild; child != nil; child = child.NextSibling {
		if child.Data != "span" {
			continue
		}
		alias := site.ElementText(child)
		key := titleKey(alias, keys.year)
		aliasKnown = aliasKnown || key != "" && key != primary && slices.Contains(keys.exact, key)
		names = append(names, alias)
	}
	if evidence := keys.pageEvidence(primary, aliasKnown, names); evidence != noTitle {
		return title, evidence
	}
	return "", noTitle
}

// TV and streaming series, like OVAs and specials, are classified differently
// by the two catalogs.
var neighbourFormats = map[string]string{"tv": "ona", "ona": "tv", "ova": "special", "special": "ova"}

func matchesFormat(text, format string) bool {
	published := publisherFormat(text)
	return published != "" && (published == format || published == neighbourFormats[format])
}

func publisherFormat(text string) string {
	kind := strings.TrimSpace(strings.TrimPrefix(text, "tipo:"))
	switch kind {
	case "serie":
		return "tv"
	case "pelicula", "película":
		return "movie"
	case "especial":
		return "special"
	default:
		return kind
	}
}

func premiereDate(text string) time.Time {
	parts := emission.FindStringSubmatch(text)
	if parts == nil {
		return time.Time{}
	}
	day, _ := strconv.Atoi(parts[1])
	month := slices.Index(months, parts[2]) + 1
	year, _ := strconv.Atoi(parts[3])
	date := time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC)
	if month == 0 || day != date.Day() {
		return time.Time{}
	}
	return date
}
