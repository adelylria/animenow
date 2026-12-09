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
	slug := editions.Slug(anime.Title)
	start, err := time.Parse(time.DateOnly, anime.StartDate)
	if slug == "" || err != nil {
		return SeriesPage{}, nil
	}
	year := start.Format("2006")
	keys := animeTitleKeys(anime, year)
	scheduled := scheduleCandidate(ctx, client, anime, keys, year)
	verify := func(candidate string) (SeriesPage, error) {
		return fetchMatchingSeries(ctx, client, candidate, anime, start, keys, candidate == scheduled)
	}
	candidates := seriesCandidates(slug, anime)
	hint := scheduled
	var directoryErr error
	if anime.Status == "finished" {
		// Most finished titles still use the ordinary slug. Only unresolved
		// titles need a shared directory lookup before trying other variants.
		series, err := verify(slug)
		if err != nil || series.Doc != nil {
			return series, err
		}
		candidates = candidates[1:]
		hint, directoryErr = directoryCandidate(ctx, client, anime, start, keys)
		if errors.Is(directoryErr, providerhttp.ErrNotFound) {
			directoryErr = nil
		}
	}
	if hint != "" && hint != slug {
		candidates = slices.DeleteFunc(candidates, func(value string) bool { return value == hint })
		candidates = slices.Insert(candidates, 0, hint)
	}
	for _, candidate := range candidates {
		series, err := verify(candidate)
		if err != nil || series.Doc != nil {
			return series, err
		}
	}
	return SeriesPage{}, directoryErr
}

func fetchMatchingSeries(ctx context.Context, client *providerhttp.Client, slug string, anime catalog.Anime, start time.Time, keys []string, fromSchedule bool) (SeriesPage, error) {
	series, err := fetchSeries(ctx, client, slug)
	if errors.Is(err, providerhttp.ErrNotFound) {
		return SeriesPage{}, nil
	}
	if err != nil {
		return SeriesPage{}, err
	}
	if title := series.matchingTitle(anime, start, keys, fromSchedule); title != "" {
		series.ExpectedTitle = title
		return series, nil
	}
	return SeriesPage{}, nil
}

var titleApostrophes = strings.NewReplacer("'", "", "’", "", "ʼ", "")

func matchSlug(title string) string {
	return editions.Slug(titleApostrophes.Replace(title))
}

func seriesCandidates(slug string, anime catalog.Anime) []string {
	candidates := []string{slug}
	if compact := matchSlug(anime.Title); compact != slug {
		candidates = append(candidates, compact)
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

func fetchSeries(ctx context.Context, client *providerhttp.Client, slug string) (SeriesPage, error) {
	address := site.Origin + url.PathEscape(slug) + "/"
	doc, err := client.GetHTML(ctx, address, 6*time.Hour)
	return SeriesPage{Doc: doc, URL: address, Slug: slug}, err
}

var emission = regexp.MustCompile(`\b(\d{1,2}) de ([a-z]+) de (\d{4})\b`)
var months = []string{"enero", "febrero", "marzo", "abril", "mayo", "junio", "julio", "agosto", "septiembre", "octubre", "noviembre", "diciembre"}

func (s SeriesPage) matchingTitle(anime catalog.Anime, start time.Time, keys []string, fromSchedule bool) string {
	title, corroborated := s.confirmedTitle(keys, start.Format("2006"))
	if title == "" {
		return ""
	}
	format := strings.ToLower(anime.Format)
	// JKAnime dates this TV premiere July 4; Kitsu dates it July 5 in Japan.
	dragonBallPremiere := anime.ID == "10879" && keys[0] == "dragonballsuper" &&
		format == "tv" && start.Format(time.DateOnly) == "2015-07-05"
	checkSingleRelease := singleEpisodeFilm(anime, format) && titleKey(title, start.Format("2006")) == keys[0]
	match := s.matchDetails(format, start, fromSchedule, corroborated, dragonBallPremiere)
	if match.hasStart && match.hasFormat || checkSingleRelease && match.exactDate && match.streaming && match.singleEpisode {
		return title
	}
	return ""
}

type seriesMatch struct {
	hasStart, hasFormat                 bool
	exactDate, streaming, singleEpisode bool
}

func (s SeriesPage) matchDetails(format string, start time.Time, fromSchedule, corroborated, dragonBallPremiere bool) seriesMatch {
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
			date := premiereDate(text)
			match.exactDate = match.exactDate || date.Equal(start)
			match.hasStart = match.hasStart || matchesPremiere(date, start, fromSchedule, corroborated, dragonBallPremiere)
		}
		if value, found := strings.CutPrefix(text, "episodios:"); found {
			match.singleEpisode = match.singleEpisode || strings.TrimSpace(value) == "1"
		}
	}
	return match
}

func singleEpisodeFilm(anime catalog.Anime, format string) bool {
	// A feature released on streaming can be listed as a one-episode ONA.
	return anime.Status == "finished" && format == "movie" && anime.EpisodeCount == 1
}

func (s SeriesPage) confirmedTitle(keys []string, year string) (string, bool) {
	info := site.FirstElement(s.Doc, "div", "anime_info")
	title := site.ElementText(site.FirstElement(info, "h3", ""))
	primary := titleKey(title, year)
	if primary == "" {
		return "", false
	}
	primaryMatches := slices.Contains(keys, primary)
	for child := info.FirstChild; child != nil; child = child.NextSibling {
		if child.Data != "span" {
			continue
		}
		if key := titleKey(site.ElementText(child), year); key != "" && key != primary && slices.Contains(keys, key) {
			return title, primaryMatches
		}
	}
	if primaryMatches {
		return title, false
	}
	return "", false
}

func matchesFormat(text, format string) bool {
	published := publisherFormat(text)
	// TV and streaming can be classified differently by the two catalogs.
	return published == format || strings.TrimSpace(strings.TrimPrefix(text, "tipo:")) == format ||
		published == "ona" && format == "tv" || published == "tv" && format == "ona"
}

func publisherFormat(text string) string {
	kind := strings.TrimSpace(strings.TrimPrefix(text, "tipo:"))
	switch kind {
	case "serie":
		return "tv"
	case "película":
		return "movie"
	case "especial":
		return "special"
	default:
		return kind
	}
}

func matchesPremiere(date, start time.Time, fromSchedule, corroborated, dragonBallPremiere bool) bool {
	if date.IsZero() {
		return false
	}
	if date.Equal(start) || fromSchedule && date.Sub(start).Abs() == 24*time.Hour {
		return true
	}
	// With two matching names and a timetable entry, allow a streaming
	// premiere a week before the weekly TV broadcast.
	return fromSchedule && corroborated && date.Equal(start.AddDate(0, 0, 7)) ||
		dragonBallPremiere && date.Equal(start.AddDate(0, 0, -1))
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
