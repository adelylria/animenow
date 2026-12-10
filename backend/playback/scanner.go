package playback

import (
	"context"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/playback/availability"
)

// AvailabilityScanner builds the scanner for the verified-count API using the
// same listing and resolution caches as the player.
func (s *Service) AvailabilityScanner() *availability.Service {
	return availability.New(s.verificationSources)
}

func (s *Service) verificationSources(id string) []availability.Source {
	sources := make([]availability.Source, 0, len(s.providers))
	for _, provider := range s.providers {
		if _, ok := playbackSource(id, provider.id); !ok {
			continue
		}
		source := availability.Source{
			Primary: provider.id == providerJKAnime,
			List: func(ctx context.Context, cursor string) (availability.Page, error) {
				page, err := s.list(ctx, id, provider.id, cursor, nil)
				return availability.Page{
					Candidates: verificationCandidates(page.Editions), Next: page.Next,
					Partial: page.Partial, SeriesMissing: page.seriesMissing,
				}, err
			},
			Verify: func(ctx context.Context, number, edition string) (bool, error) {
				options, err := s.episodeOptions(ctx, id, number, string(provider.id), edition, false)
				if len(options.Unavailable) > 0 && err == nil {
					err = catalog.ErrUnavailable
				}
				return len(options.Editions) > 0, err
			},
		}
		if provider.listChapters != nil {
			source.ListChapters = func(ctx context.Context, cursor string, onChapter func([]availability.Candidate)) (availability.Page, error) {
				page, err := s.listWhileChecking(ctx, id, provider.id, cursor, func(rows []ListedEdition) {
					onChapter(verificationCandidates(rows))
				})
				return availability.Page{Next: page.Next, Partial: page.Partial, SeriesMissing: page.seriesMissing}, err
			}
		}
		if provider.publishedTotal != nil {
			source.Preview = func(ctx context.Context) (int, bool, error) {
				anime, err := s.anime(ctx, id)
				if err != nil {
					return 0, false, err
				}
				total, err := provider.publishedTotal(ctx, s.http, anime)
				return total.Total, total.SeriesMissing, err
			}
		}
		sources = append(sources, source)
	}
	return sources
}

func verificationCandidates(rows []ListedEdition) []availability.Candidate {
	candidates := make([]availability.Candidate, len(rows))
	for i, row := range rows {
		candidates[i] = availability.Candidate{Episode: row.Episode, EditionID: row.ID}
	}
	return candidates
}
