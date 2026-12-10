// Package kitsu queries the public Kitsu anime catalog and episode guide.
package kitsu

import (
	"context"
	"encoding/json"
	"maps"
	"math"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/providerhttp"
)

type Provider struct {
	http *providerhttp.Client
}

func New(client *providerhttp.Client) *Provider {
	return &Provider{http: client}
}

const (
	kitsuBase       = "https://kitsu.app/api/edge/anime"
	animeFields     = "canonicalTitle,titles,abbreviatedTitles,posterImage,synopsis,description,startDate,subtype,status,episodeCount,slug"
	episodeFields   = "canonicalTitle,titles,number,seasonNumber,airdate"
	catalogTTL      = 5 * time.Minute
	animeTTL        = 4 * time.Hour
	episodeTTL      = time.Hour
	kitsuMappingTTL = 12 * time.Hour
)

type kitsuResource[T any] struct {
	ID         string `json:"id"`
	Attributes T      `json:"attributes"`
}

type kitsuDetail[T any] struct {
	Data kitsuResource[T] `json:"data"`
}

type kitsuPage[T any] struct {
	Data  []kitsuResource[T]    `json:"data"`
	Meta  struct{ Count int }   `json:"meta"`
	Links struct{ Next string } `json:"links"`
}

type kitsuTitles struct {
	CanonicalTitle string            `json:"canonicalTitle"`
	Titles         map[string]string `json:"titles"`
}

func (t kitsuTitles) title() string {
	for _, v := range []string{t.CanonicalTitle, t.Titles["en_jp"], t.Titles["en"], t.Titles["ja_jp"]} {
		if title := strings.TrimSpace(v); title != "" {
			return title
		}
	}
	return ""
}

type kitsuAnime struct {
	kitsuTitles
	PosterImage       struct{ Medium, Large, Original string } `json:"posterImage"`
	Synopsis          string                                   `json:"synopsis"`
	Description       string                                   `json:"description"`
	StartDate         string                                   `json:"startDate"`
	Subtype           string                                   `json:"subtype"`
	Status            string                                   `json:"status"`
	AbbreviatedTitles []string                                 `json:"abbreviatedTitles"`
	EpisodeCount      int                                      `json:"episodeCount"`
	Slug              string                                   `json:"slug"`
}

func (a kitsuAnime) alternateTitles(title string) []string {
	candidates := make([]string, 0, len(a.Titles)+len(a.AbbreviatedTitles))
	for _, locale := range slices.Sorted(maps.Keys(a.Titles)) {
		candidates = append(candidates, a.Titles[locale])
	}
	candidates = append(candidates, a.AbbreviatedTitles...)
	seen := map[string]bool{strings.ToLower(title): true}
	alternates := candidates[:0]
	for _, candidate := range candidates {
		candidate = strings.TrimSpace(candidate)
		key := strings.ToLower(candidate)
		if candidate != "" && !seen[key] {
			seen[key] = true
			alternates = append(alternates, candidate)
		}
	}
	return alternates
}

func coverURL(urls ...string) string {
	for _, value := range urls {
		u, err := url.Parse(value)
		if err == nil && u.User == nil && u.Scheme == "https" && (u.Host == "media.kitsu.app" || u.Host == "media.kitsu.io") {
			return u.String()
		}
	}
	return ""
}

func (a kitsuAnime) anime(id string, detail bool) catalog.Anime {
	image := a.PosterImage
	cover := coverURL(image.Medium, image.Large, image.Original)
	if detail {
		cover = coverURL(image.Large, image.Original, image.Medium)
	}
	description := strings.TrimSpace(a.Synopsis)
	if description == "" {
		description = strings.TrimSpace(a.Description)
	}
	title := a.title()
	return catalog.Anime{
		ID: id, Title: title, Cover: cover, Description: description,
		Format: a.Subtype, StartDate: a.StartDate,
		Status: airingStatus(a.Status), AlternateTitles: a.alternateTitles(title), EpisodeCount: a.EpisodeCount,
		CatalogSlug: a.Slug,
	}
}

func airingStatus(status string) string {
	switch status {
	case "current", "finished", "upcoming", "unreleased", "tba":
		return status
	default:
		return ""
	}
}

func pageParams(page int) (url.Values, error) {
	if page < 1 || page-1 > math.MaxInt/catalog.PageSize {
		return nil, catalog.ErrInvalidInput
	}
	return url.Values{
		"page[limit]": {strconv.Itoa(catalog.PageSize)}, "page[offset]": {strconv.Itoa((page - 1) * catalog.PageSize)},
	}, nil
}

func animeURL(id string) string {
	return kitsuBase + "/" + id + "?" + url.Values{"fields[anime]": {animeFields}}.Encode()
}

// subtype spells a catalog format the way Kitsu's filter expects it.
func subtype(format string) string {
	switch format {
	case "tv", "ova", "ona":
		return strings.ToUpper(format)
	}
	return format
}

func (s *Provider) Catalog(ctx context.Context, q string, filter catalog.Filter, page int) (catalog.CatalogPage, error) {
	params, err := pageParams(page)
	if err != nil || utf8.RuneCountInString(q) > 200 {
		return catalog.CatalogPage{}, catalog.ErrInvalidInput
	}
	params.Set("fields[anime]", animeFields)
	if query := strings.ToLower(strings.Join(strings.Fields(q), " ")); query != "" {
		params.Set("filter[text]", query)
	} else {
		// Kitsu applies these release-date filters before paginating the catalog.
		params.Set("filter[status]", "current,finished")
		params.Set("sort", "-startDate,popularityRank")
	}
	if filter.Format != "" {
		params.Set("filter[subtype]", subtype(filter.Format))
	}
	if filter.Genre != "" {
		params.Set("filter[categories]", filter.Genre)
	}
	if filter.Year != 0 {
		params.Set("filter[year]", strconv.Itoa(filter.Year))
	}
	var data kitsuPage[kitsuAnime]
	if err := s.http.GetJSON(ctx, kitsuBase+"?"+params.Encode(), catalogTTL, &data); err != nil {
		return catalog.CatalogPage{}, err
	}
	if data.Data == nil {
		return catalog.CatalogPage{}, catalog.ErrUnavailable
	}
	result := catalog.CatalogPage{Entries: make([]catalog.Anime, 0, len(data.Data)), Page: page, Total: data.Meta.Count, HasNext: data.Links.Next != ""}
	for _, resource := range data.Data {
		if !catalog.ValidID(resource.ID) {
			return catalog.CatalogPage{}, catalog.ErrUnavailable
		}
		result.Entries = append(result.Entries, resource.Attributes.anime(resource.ID, false))
		s.rememberAnime(resource)
	}
	return result, nil
}

// The collection and detail requests use identical fieldsets. Opening a card
// can therefore reuse the resource that Kitsu just sent with the collection.
func (s *Provider) rememberAnime(resource kitsuResource[kitsuAnime]) {
	s.http.RememberJSON(animeURL(resource.ID), animeTTL, kitsuDetail[kitsuAnime]{Data: resource})
}

func (s *Provider) Anime(ctx context.Context, id string) (catalog.Anime, error) {
	if !catalog.ValidID(id) {
		return catalog.Anime{}, catalog.ErrInvalidInput
	}
	var result kitsuDetail[kitsuAnime]
	if err := s.http.GetJSON(ctx, animeURL(id), animeTTL, &result); err != nil {
		return catalog.Anime{}, err
	}
	if result.Data.ID != id {
		return catalog.Anime{}, catalog.ErrUnavailable
	}
	return result.Data.Attributes.anime(id, true), nil
}

type kitsuEpisode struct {
	kitsuTitles
	Number       json.Number `json:"number"`
	SeasonNumber json.Number `json:"seasonNumber"`
	Airdate      string      `json:"airdate"`
}

func (s *Provider) KitsuEpisodes(ctx context.Context, id string, page int) (catalog.EpisodePage, error) {
	params, err := pageParams(page)
	if err != nil || !catalog.ValidID(id) {
		return catalog.EpisodePage{}, catalog.ErrInvalidInput
	}
	params.Set("fields[episodes]", episodeFields)
	var data kitsuPage[kitsuEpisode]
	if err := s.http.GetJSON(ctx, kitsuBase+"/"+id+"/episodes?"+params.Encode(), episodeTTL, &data); err != nil {
		return catalog.EpisodePage{}, err
	}
	if data.Data == nil {
		return catalog.EpisodePage{}, catalog.ErrUnavailable
	}
	result := catalog.EpisodePage{Episodes: make([]catalog.Episode, 0, len(data.Data)), Page: page, Total: data.Meta.Count, HasNext: data.Links.Next != ""}
	for _, resource := range data.Data {
		a := resource.Attributes
		result.Episodes = append(result.Episodes, catalog.Episode{
			ID: resource.ID, Title: a.title(), Number: a.Number.String(), Season: a.SeasonNumber.String(),
			Kind: "regular", AirDate: a.Airdate,
		})
	}
	return result, nil
}

type kitsuMapping struct {
	ExternalSite string `json:"externalSite"`
	ExternalID   string `json:"externalId"`
}

func (m kitsuMapping) addTo(ids catalog.Mappings, ambiguous map[string]bool) {
	name, id := m.ExternalSite, m.ExternalID
	if name == "" || id == "" || ambiguous[name] {
		return
	}
	if previous, ok := ids[name]; ok && previous != id {
		delete(ids, name)
		ambiguous[name] = true
		return
	}
	ids[name] = id
}

func (s *Provider) Mappings(ctx context.Context, id string) (catalog.Mappings, error) {
	if !catalog.ValidID(id) {
		return nil, catalog.ErrInvalidInput
	}
	ids := make(catalog.Mappings)
	ambiguous := make(map[string]bool)
	for page := 1; page <= 20; page++ {
		params, _ := pageParams(page)
		params.Set("fields[mappings]", "externalSite,externalId")
		var data kitsuPage[kitsuMapping]
		if err := s.http.GetJSON(ctx, kitsuBase+"/"+id+"/mappings?"+params.Encode(), kitsuMappingTTL, &data); err != nil {
			return nil, err
		}
		if data.Data == nil {
			return nil, catalog.ErrUnavailable
		}
		for _, resource := range data.Data {
			resource.Attributes.addTo(ids, ambiguous)
		}
		if data.Links.Next == "" {
			return ids, nil
		}
	}
	// A partial set cannot establish a unique external identity.
	return nil, catalog.ErrUnavailable
}
