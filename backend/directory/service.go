// Package directory coordinates the live catalog and its episode guides.
package directory

import (
	"context"
	"math"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/providerhttp"
	"github.com/adelylria/animenow/backend/providers/bangumi"
	jkcatalog "github.com/adelylria/animenow/backend/providers/jkanime/catalog"
	"github.com/adelylria/animenow/backend/providers/kitsu"
	"github.com/adelylria/animenow/backend/providers/tenrai"
	"github.com/adelylria/animenow/backend/providers/tmdb"
	"github.com/adelylria/animenow/backend/providers/tvmaze"
	"github.com/adelylria/animenow/backend/providers/wikidata"
	"github.com/adelylria/animenow/backend/providers/wikipedia"
)

type Service struct {
	client *providerhttp.Client
	kitsu  *kitsu.Provider
}

func New(client *providerhttp.Client) *Service {
	return &Service{client: client, kitsu: kitsu.New(client)}
}

func (s *Service) Catalog(ctx context.Context, query string, page int) (catalog.CatalogPage, error) {
	return s.kitsu.Catalog(ctx, query, page)
}

func (s *Service) Anime(ctx context.Context, id string) (catalog.Anime, error) {
	if slug, ok := catalog.JKAnimeSlug(id); ok {
		return jkcatalog.Series(ctx, s.client, slug)
	}
	return s.kitsu.Anime(ctx, id)
}

// Sources uses Kitsu's mappings to discover candidate guides. Remote lookups
// happen separately so a slow provider cannot delay the initial episode list.
func (s *Service) Sources(ctx context.Context, id string) ([]catalog.Source, error) {
	if _, ok := catalog.JKAnimeSlug(id); ok {
		return []catalog.Source{}, nil
	}
	m, err := s.kitsu.Mappings(ctx, id)
	if err != nil {
		return nil, err
	}
	sources := []catalog.Source{{ID: "kitsu", Name: "Kitsu"}}
	mal := m.FirstID("myanimelist/anime")
	tvdb, _ := m.TVDB()
	hasTV := tvdb != "" || m.IMDb() != ""
	if hasTV || mal != "" || m.FirstID("tvmaze") != "" {
		sources = append(sources, catalog.Source{ID: "tvmaze", Name: "TVmaze"})
	}
	if mal != "" || m.FirstID("bangumi", "bangumi/anime") != "" {
		sources = append(sources, catalog.Source{ID: "bangumi", Name: "Bangumi"})
	}
	if mal != "" {
		sources = append(sources, catalog.Source{ID: "jikan", Name: "Tenrai · MyAnimeList"})
	}
	if tmdb.Enabled() && (hasTV || mal != "" || m.FirstID("themoviedb/tv", "tmdb/tv") != "") {
		sources = append(sources, catalog.Source{ID: "tmdb", Name: "TMDB"})
	}
	return sources, nil
}

var episodeGuides = map[string]func(context.Context, *providerhttp.Client, catalog.Mappings, int) (catalog.EpisodePage, error){
	"tvmaze":  tvmaze.Episodes,
	"bangumi": bangumi.Episodes,
	"jikan":   tenrai.Episodes, // Keep the existing local API identifier for the MyAnimeList guide.
	"tmdb":    tmdb.Episodes,
}

func (s *Service) Episodes(ctx context.Context, id, source string, page int) (catalog.EpisodePage, error) {
	if !catalog.ValidID(id) || page < 1 || page > math.MaxInt/catalog.PageSize {
		return catalog.EpisodePage{}, catalog.ErrInvalidInput
	}
	if source == "kitsu" {
		return s.kitsu.KitsuEpisodes(ctx, id, page)
	}
	load, ok := episodeGuides[source]
	if !ok {
		return catalog.EpisodePage{}, catalog.ErrInvalidInput
	}
	m, err := s.kitsu.Mappings(ctx, id)
	if err != nil {
		return catalog.EpisodePage{}, err
	}
	return load(ctx, s.client, m, page)
}

func (s *Service) Introduction(ctx context.Context, id string) (catalog.Introduction, error) {
	if _, ok := catalog.JKAnimeSlug(id); ok {
		return catalog.Introduction{}, nil
	}
	m, err := s.kitsu.Mappings(ctx, id)
	if err != nil {
		return catalog.Introduction{}, err
	}
	links, err := wikidata.ForMAL(ctx, s.client, m.FirstID("myanimelist/anime"))
	if err != nil || links.SpanishArticle == "" {
		return catalog.Introduction{}, err
	}
	return wikipedia.Extract(ctx, s.client, links.SpanishArticle)
}
