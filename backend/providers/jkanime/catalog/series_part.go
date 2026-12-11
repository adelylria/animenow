package catalog

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/providerhttp"
	"github.com/adelylria/animenow/backend/providers/jkanime/site"
)

// EpisodeRange is the inclusive range of published episodes for one part.
type EpisodeRange struct {
	First, Last int
}

func (r EpisodeRange) Count() int { return r.Last - r.First + 1 }

func (r EpisodeRange) Contains(number int) bool { return number >= r.First && number <= r.Last }

func (r EpisodeRange) Allows(number string) bool {
	n, err := strconv.Atoi(number)
	return err == nil && r.Contains(n) && strconv.Itoa(n) == number
}

type seasonPart struct {
	slug, premiere, format string
	episodes               EpisodeRange
}

// AllowsEpisode applies known part bounds before requesting an episode page.
func AllowsEpisode(anime catalog.Anime, number string) bool {
	part, _ := catalogSeasonPart(anime)
	return part.slug == "" || part.episodes.Allows(number)
}

func catalogSeasonPart(anime catalog.Anime) (seasonPart, bool) {
	if part, known := verifiedSeasonPart(anime); known {
		return part, true
	}
	// Like Link Click, some first parts retain the slug of the overall season.
	// The matching publisher premiere and the Kitsu count bound those episodes.
	format := strings.ToLower(anime.Format)
	if anime.Status != "finished" || (format != "ona" && format != "tv") ||
		anime.EpisodeCount < 1 || anime.EpisodeCount > site.ChapterPageSize || !catalog.ValidJKAnimeSlug(anime.CatalogSlug) {
		return seasonPart{}, false
	}
	titleSlug := matchSlug(anime.Title)
	for _, suffix := range []string{"-part-1", "-part-one"} {
		if stem, ok := strings.CutSuffix(titleSlug, suffix); ok && stem == anime.CatalogSlug {
			return seasonPart{
				slug: stem, premiere: anime.StartDate, format: format, episodes: EpisodeRange{1, anime.EpisodeCount},
			}, false
		}
	}
	return seasonPart{}, false
}

func (p seasonPart) open(ctx context.Context, client *providerhttp.Client) (SeriesPage, error) {
	start, err := time.Parse(time.DateOnly, p.premiere)
	if err != nil {
		return SeriesPage{}, nil
	}
	series, err := scheduledSeries(ctx, client, p.slug)
	if errors.Is(err, catalog.ErrNotFound) || errors.Is(err, providerhttp.ErrNotFound) {
		return SeriesPage{}, nil
	}
	if err != nil {
		return SeriesPage{}, err
	}
	year := start.Format("2006")
	keys := titleKeys{year: year, exact: []string{titleKey(p.slug, year)}}
	title := series.matchingTitle(catalog.Anime{Format: p.format}, start, keys)
	if title == "" {
		return SeriesPage{}, nil
	}
	series.ExpectedTitle = title
	series.Episodes = p.episodes
	return series, nil
}
