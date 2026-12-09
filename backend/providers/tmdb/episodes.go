package tmdb

import (
	"context"
	"fmt"
	"os"
	"sort"
	"strconv"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/providerhttp"
	"github.com/adelylria/animenow/backend/providers/wikidata"
)

const tmdbAPI = "https://api.themoviedb.org/3"

// Enabled reports whether a TMDB bearer token is configured.
func Enabled() bool {
	return os.Getenv("ANIMENOW_TMDB_TOKEN") != ""
}

func seriesID(ctx context.Context, client *providerhttp.Client, mapping catalog.Mappings) (string, error) {
	if id := mapping.FirstID("themoviedb/tv", "tmdb/tv"); id != "" {
		return id, nil
	}
	// TMDB's external-ID lookup distinguishes television series and films.
	// Only a single series match can provide a season listing.
	reference, _ := mapping.TVDB()
	kind := "tvdb_id"
	if imdb := mapping.IMDb(); reference == "" && imdb != "" {
		reference, kind = imdb, "imdb_id"
	}
	if reference != "" {
		var matches struct {
			TV []struct{ ID int } `json:"tv_results"`
		}
		if err := client.GetJSON(ctx, tmdbAPI+"/find/"+reference+"?external_source="+kind, catalog.MappingTTL, &matches); err != nil {
			return "", err
		}
		if len(matches.TV) == 1 && matches.TV[0].ID > 0 {
			return strconv.Itoa(matches.TV[0].ID), nil
		}
	}
	match, err := wikidata.ForMAL(ctx, client, mapping.FirstID("myanimelist/anime"))
	return match.TMDB, err
}

type tmdbSeason struct {
	Number int `json:"season_number"`
	Count  int `json:"episode_count"`
}

func listSeasons(ctx context.Context, client *providerhttp.Client, show string) ([]tmdbSeason, error) {
	var info struct{ Seasons []tmdbSeason }
	if err := client.GetJSON(ctx, show+"?language=es-ES", catalog.GuideTTL, &info); err != nil {
		return nil, err
	}
	// Present numbered seasons first. TMDB records specials as season zero.
	sort.Slice(info.Seasons, func(i, j int) bool {
		a, b := info.Seasons[i].Number, info.Seasons[j].Number
		return a != 0 && (b == 0 || a < b)
	})
	return info.Seasons, nil
}

// Episodes retrieves one page of episode metadata from TMDB.
func Episodes(ctx context.Context, client *providerhttp.Client, mapping catalog.Mappings, page int) (catalog.EpisodePage, error) {
	if !Enabled() {
		return catalog.EmptyGuide(page), nil
	}
	id, err := seriesID(ctx, client, mapping)
	if err != nil {
		return catalog.MappedLookupError(page, err)
	}
	if id == "" {
		return catalog.EmptyGuide(page), nil
	}
	show := tmdbAPI + "/tv/" + id
	seasons, err := listSeasons(ctx, client, show)
	if err != nil {
		return catalog.MappedLookupError(page, err)
	}
	window := catalog.EpisodePage{Page: page, Episodes: []catalog.Episode{}, URL: "https://www.themoviedb.org/tv/" + id}
	offset := (page - 1) * catalog.PageSize
	_, scoped := mapping.TVDB()
	for _, season := range seasons {
		if season.Count < 1 || (scoped != "" && scoped != strconv.Itoa(season.Number)) {
			continue
		}
		start := window.Total
		window.Total += season.Count
		if window.Total <= offset || start >= offset+catalog.PageSize {
			continue
		}
		rows, err := season.episodes(ctx, client, show, max(offset-start, 0), min(offset+catalog.PageSize-start, season.Count))
		if err != nil {
			return catalog.EpisodePage{}, err
		}
		window.Episodes = append(window.Episodes, rows...)
	}
	window.HasNext = window.Total > offset+catalog.PageSize
	return window, nil
}

func (s tmdbSeason) episodes(ctx context.Context, client *providerhttp.Client, show string, first, last int) ([]catalog.Episode, error) {
	var part struct {
		Episodes []struct {
			ID      int
			Name    string
			Number  int    `json:"episode_number"`
			AirDate string `json:"air_date"`
		}
	}
	address := fmt.Sprintf("%s/season/%d?language=es-ES", show, s.Number)
	if err := client.GetJSON(ctx, address, catalog.GuideTTL, &part); err != nil {
		return nil, err
	}
	kind := "regular"
	if s.Number == 0 {
		kind = "special"
	}
	rows := part.Episodes[min(first, len(part.Episodes)):min(last, len(part.Episodes))]
	episodes := make([]catalog.Episode, 0, len(rows))
	for _, row := range rows {
		episodes = append(episodes, catalog.Episode{
			ID: strconv.Itoa(row.ID), Title: row.Name, Kind: kind, AirDate: row.AirDate,
			Season: strconv.Itoa(s.Number), Number: strconv.Itoa(row.Number),
		})
	}
	return episodes, nil
}
