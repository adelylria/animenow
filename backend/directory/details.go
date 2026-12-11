package directory

import (
	"context"

	"github.com/adelylria/animenow/backend/catalog"
	jkcatalog "github.com/adelylria/animenow/backend/providers/jkanime/catalog"
	jkcharacters "github.com/adelylria/animenow/backend/providers/jkanime/characters"
)

// Related lists the other entries of the franchise, the closest first. A
// publisher series lists the publisher's and a catalog entry the catalog's,
// so each opens the same kind of ficha.
func (s *Service) Related(ctx context.Context, id string) (catalog.Related, error) {
	entries, err := s.relatedEntries(ctx, id)
	if err != nil {
		return catalog.Related{}, err
	}
	catalog.SortRelated(entries)
	return catalog.Related{Entries: entries}, nil
}

func (s *Service) relatedEntries(ctx context.Context, id string) ([]catalog.RelatedSeries, error) {
	if _, official := catalog.ThreeCatProgram(id); !official && !isPublisherSeries(id) {
		return s.kitsu.Related(ctx, id)
	}
	series, err := s.publisherSeries(ctx, id)
	if err != nil || series.Doc == nil {
		return []catalog.RelatedSeries{}, err
	}
	return series.Related(), nil
}

// Info describes the series as its publisher lists it. A catalog entry uses
// the publisher series it matches; without one the information is empty.
func (s *Service) Info(ctx context.Context, id string) (catalog.SeriesInfo, error) {
	series, err := s.publisherSeries(ctx, id)
	if err != nil || series.Doc == nil {
		return catalog.SeriesInfo{}, err
	}
	return series.Info(), nil
}

// Cast lists the characters of the publisher series the entry opens.
func (s *Service) Cast(ctx context.Context, id string) (catalog.Cast, error) {
	if _, official := catalog.ThreeCatProgram(id); official {
		return catalog.Cast{Characters: []catalog.Character{}}, nil
	}
	anime, err := s.publisherAnime(ctx, id)
	if err != nil {
		return catalog.Cast{}, err
	}
	return jkcharacters.Cast(ctx, s.client, anime)
}

func isPublisherSeries(id string) bool {
	_, ok := catalog.JKAnimeSlug(id)
	return ok
}

// publisherAnime is the entry that opens the publisher's series. A publisher
// series needs only its ID.
func (s *Service) publisherAnime(ctx context.Context, id string) (catalog.Anime, error) {
	if isPublisherSeries(id) {
		return catalog.Anime{ID: id}, nil
	}
	return s.Anime(ctx, id)
}

// publisherSeries opens the publisher's page of an entry. The broadcaster's
// programs and the unmatched entries have none.
func (s *Service) publisherSeries(ctx context.Context, id string) (jkcatalog.SeriesPage, error) {
	if _, official := catalog.ThreeCatProgram(id); official {
		return jkcatalog.SeriesPage{}, nil
	}
	anime, err := s.publisherAnime(ctx, id)
	if err != nil {
		return jkcatalog.SeriesPage{}, err
	}
	return jkcatalog.Open(ctx, s.client, anime)
}
