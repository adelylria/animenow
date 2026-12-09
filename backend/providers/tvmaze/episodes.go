package tvmaze

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/providerhttp"
	"github.com/adelylria/animenow/backend/providers/wikidata"
)

const tvmazeAPI = "https://api.tvmaze.com"

// Episodes retrieves one page of episode metadata from TVmaze.
func Episodes(ctx context.Context, client *providerhttp.Client, mapping catalog.Mappings, page int) (catalog.EpisodePage, error) {
	tvdbID, scopedSeason := mapping.TVDB()
	showID, err := seriesID(ctx, client, mapping, tvdbID)
	if err != nil {
		return catalog.MappedLookupError(page, err)
	}
	if showID == "" {
		return catalog.EmptyGuide(page), nil
	}

	path := "/shows/" + showID
	episodesPath := path + "/episodes?specials=1"
	if scopedSeason != "" {
		seasonID, err := findSeason(ctx, client, path, scopedSeason)
		if err != nil {
			return catalog.EpisodePage{}, err
		}
		if seasonID < 1 {
			return catalog.EmptyGuide(page), nil
		}
		episodesPath = "/seasons/" + strconv.Itoa(seasonID) + "/episodes?specials=1"
	}

	var data []struct {
		ID                  int
		Name, Type, Airdate string
		Season, Number      json.Number
	}
	if err := client.GetJSON(ctx, tvmazeAPI+episodesPath, catalog.GuideTTL, &data); err != nil {
		return catalog.EpisodePage{}, err
	}
	episodes := make([]catalog.Episode, 0, len(data))
	for _, row := range data {
		kind := "regular"
		if row.Type != "regular" {
			kind = "special"
		}
		episodes = append(episodes, catalog.Episode{
			ID: strconv.Itoa(row.ID), Title: row.Name, Kind: kind, AirDate: row.Airdate,
			Season: row.Season.String(), Number: row.Number.String(),
		})
	}
	return catalog.EpisodeSlice(episodes, page, "https://www.tvmaze.com"+path), nil
}

func findSeason(ctx context.Context, client *providerhttp.Client, showPath, number string) (int, error) {
	var seasons []struct{ ID, Number int }
	if err := client.GetJSON(ctx, tvmazeAPI+showPath+"/seasons", catalog.GuideTTL, &seasons); err != nil {
		return 0, err
	}
	var id int
	for _, season := range seasons {
		if strconv.Itoa(season.Number) != number {
			continue
		}
		if id != 0 {
			return 0, nil
		}
		id = season.ID
	}
	return id, nil
}

func seriesID(ctx context.Context, client *providerhttp.Client, mapping catalog.Mappings, tvdbID string) (string, error) {
	if direct := mapping.FirstID("tvmaze"); direct != "" {
		return direct, nil
	}
	var lookups []string
	if tvdbID != "" {
		lookups = append(lookups, "thetvdb="+tvdbID)
	}
	if imdb := mapping.IMDb(); imdb != "" {
		lookups = append(lookups, "imdb="+imdb)
	}
	for _, lookup := range lookups {
		var show struct{ ID int }
		err := client.GetJSON(ctx, tvmazeAPI+"/lookup/shows?"+lookup, catalog.MappingTTL, &show)
		if errors.Is(err, catalog.ErrNotFound) {
			continue
		}
		if err != nil {
			return "", err
		}
		if show.ID > 0 {
			return strconv.Itoa(show.ID), nil
		}
	}
	match, err := wikidata.ForMAL(ctx, client, mapping.FirstID("myanimelist/anime"))
	return match.TVmaze, err
}
