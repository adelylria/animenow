// Package episodeindex reads published episodes and totals from the provider's index.
package episodeindex

import (
	"context"
	"slices"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/editions"
	"github.com/adelylria/animenow/backend/providerhttp"
	jkplayback "github.com/adelylria/animenow/backend/providers/jkanime/playback"
	"github.com/adelylria/animenow/backend/providers/trescat"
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
	if _, ok := catalog.ThreeCatProgram(id); ok {
		return s.officialPage(ctx, id, page, number)
	}
	anime, err := s.anime(ctx, id)
	if err != nil {
		return jkplayback.IndexPage{}, err
	}
	return jkplayback.Published(ctx, s.client, anime, page, number)
}

func (s *Service) officialPage(ctx context.Context, id string, page int, number string) (jkplayback.IndexPage, error) {
	episodes, err := trescat.OfficialEpisodes(ctx, s.client, id)
	if err != nil {
		return jkplayback.IndexPage{}, err
	}
	const size = 16
	result := jkplayback.IndexPage{
		PublisherID: id, PageSize: size, Pages: (len(episodes) + size - 1) / size, Total: len(episodes),
		Episodes: []jkplayback.Chapter{},
	}
	if len(episodes) == 0 {
		return result, nil
	}
	result.Latest = episodes[len(episodes)-1].Number
	if number != "" {
		i := slices.IndexFunc(episodes, func(e trescat.OfficialEpisode) bool { return e.Number == number })
		if i >= 0 {
			result.Page = i/size + 1
			result.Episodes = append(result.Episodes, officialChapter(episodes[i]))
		}
		return result, nil
	}
	if page > result.Pages {
		return jkplayback.IndexPage{}, catalog.ErrInvalidInput
	}
	result.Page = page
	first := (page - 1) * size
	for _, e := range episodes[first:min(first+size, len(episodes))] {
		result.Episodes = append(result.Episodes, officialChapter(e))
	}
	return result, nil
}

func officialChapter(e trescat.OfficialEpisode) jkplayback.Chapter {
	return jkplayback.Chapter{Number: e.Number, Title: e.Title, Thumbnail: e.Thumbnail}
}
