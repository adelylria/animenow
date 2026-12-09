package directory

import (
	"context"

	"github.com/adelylria/animenow/backend/catalog"
	jkschedule "github.com/adelylria/animenow/backend/providers/jkanime/schedule"
)

func (s *Service) Programming(ctx context.Context) (catalog.Programming, error) {
	return jkschedule.Programming(ctx, s.client)
}

func (s *Service) WeeklySchedule(ctx context.Context) (catalog.WeeklySchedule, error) {
	return jkschedule.WeeklySchedule(ctx, s.client)
}
