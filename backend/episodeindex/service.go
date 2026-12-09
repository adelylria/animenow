// Package episodeindex reads published episodes and totals from the provider's index.
package episodeindex

import (
	"context"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/editions"
	"github.com/adelylria/animenow/backend/providerhttp"
	jkplayback "github.com/adelylria/animenow/backend/providers/jkanime/playback"
)

type Status string

const (
	Complete Status = "complete"
	Unknown  Status = "unknown"
)

type Count struct {
	Count  int    `json:"count"`
	Status Status `json:"status"`
}

type Service struct {
	client *providerhttp.Client
	anime  func(context.Context, string) (catalog.Anime, error)
}

func New(client *providerhttp.Client, anime func(context.Context, string) (catalog.Anime, error)) *Service {
	return &Service{client: client, anime: anime}
}

// Count reads the first chapter index without opening any episode.
func (s *Service) Count(ctx context.Context, id string) (Count, error) {
	if !catalog.ValidID(id) {
		return Count{}, catalog.ErrInvalidInput
	}
	anime, err := s.anime(ctx, id)
	if err != nil {
		return Count{}, err
	}
	summary, err := jkplayback.PublishedTotal(ctx, s.client, anime)
	if err != nil {
		return Count{}, err
	}
	if !summary.IndexKnown && !summary.SeriesMissing {
		return Count{Status: Unknown}, nil
	}
	return Count{Count: summary.Total, Status: Complete}, nil
}

// Page loads an index page or searches for an exact episode number.
func (s *Service) Page(ctx context.Context, id string, page int, number string) (jkplayback.IndexPage, error) {
	if !catalog.ValidAnimeID(id) || page < 1 || page > 100000 || number != "" && !editions.ValidEpisode(number) {
		return jkplayback.IndexPage{}, catalog.ErrInvalidInput
	}
	anime, err := s.anime(ctx, id)
	if err != nil {
		return jkplayback.IndexPage{}, err
	}
	return jkplayback.Published(ctx, s.client, anime, page, number)
}
