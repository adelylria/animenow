package trescat

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/editions"
	"github.com/adelylria/animenow/backend/providerhttp"
)

// OfficialIDs limits catalogue lookups to supported programmes matching the
// search. Slugs are broadcaster references, and fetched details provide titles.
func OfficialIDs(query string) []string {
	query = strings.TrimSpace(query)
	key := editions.Slug(query)
	var ids []string
	for program, slug := range officialPrograms {
		if query == "" || len(key) >= 3 && (strings.HasPrefix(slug, key) || strings.Contains("-"+slug+"-", "-"+key+"-")) {
			ids = append(ids, "3cat:"+strconv.Itoa(program))
		}
	}
	slices.Sort(ids)
	return ids
}

type programResponse struct {
	Response struct {
		Status  string `json:"status"`
		Program struct {
			ID          int            `json:"id"`
			Title       string         `json:"titol"`
			Slug        string         `json:"nombonic"`
			Description string         `json:"entradeta"`
			Images      []programImage `json:"imatges"`
			Formats     []struct {
				ID   string `json:"id"`
				Main bool   `json:"main"`
			} `json:"formats"`
		} `json:"item"`
	} `json:"resposta"`
}

// OfficialAnime uses the same programme endpoint as the broadcaster's page.
func OfficialAnime(ctx context.Context, client *providerhttp.Client, id string) (catalog.Anime, error) {
	program, slug, err := officialProgram(id)
	if err != nil {
		return catalog.Anime{}, err
	}
	address := "https://api.3cat.cat/v2/programestv/" + strconv.Itoa(program) +
		"/?_format=json&sdom=img&version=2.0&cache=180&https=true&master=yes"
	var data programResponse
	if err := client.GetJSON(ctx, address, time.Hour, &data); err != nil {
		return catalog.Anime{}, err
	}
	item := data.Response.Program
	title := strings.TrimSpace(item.Title)
	if data.Response.Status != "OK" || item.ID != program || item.Slug != slug || title == "" {
		return catalog.Anime{}, catalog.ErrUnavailable
	}
	anime := catalog.Anime{
		ID: id, Title: title, Description: strings.TrimSpace(item.Description), CatalogSlug: slug,
		Cover: programImageURL(item.Images, "img_poster", "288x422"),
	}
	for _, format := range item.Formats {
		if format.Main && format.ID == "PUFF_SDIBU" {
			anime.Format = "tv"
			break
		}
	}
	episodes, err := OfficialEpisodes(ctx, client, id)
	if err != nil {
		return catalog.Anime{}, err
	}
	anime.EpisodeCount = len(episodes)
	if len(episodes) != 0 {
		anime.StartDate = episodes[0].AirDate
	}
	return anime, nil
}
