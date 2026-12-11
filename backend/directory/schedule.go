package directory

import (
	"context"

	"github.com/adelylria/animenow/backend/catalog"
	jkranking "github.com/adelylria/animenow/backend/providers/jkanime/ranking"
	jkschedule "github.com/adelylria/animenow/backend/providers/jkanime/schedule"
)

func (s *Service) Programming(ctx context.Context) (catalog.Programming, error) {
	return jkschedule.Programming(ctx, s.client)
}

// Popular lists the series JKAnime's users are watching most.
func (s *Service) Popular(ctx context.Context) (catalog.Ranking, error) {
	return jkranking.Watching(ctx, s.client)
}

func (s *Service) WeeklySchedule(ctx context.Context) (catalog.WeeklySchedule, error) {
	return jkschedule.WeeklySchedule(ctx, s.client)
}
