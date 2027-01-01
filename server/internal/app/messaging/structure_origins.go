package messaging

import (
	"context"

	"odea/server/internal/domain"
)

func (s *Service) ListStructureOrigins(ctx context.Context, actor domain.Actor, threadID int64) (domain.ThreadOrigins, error) {
	if s.stores.StructureOrigins == nil {
		return domain.ThreadOrigins{}, nil
	}
	readings, err := s.stores.StructureOrigins.ListStructureOrigins(ctx, threadID, actor.SessionID)
	if err != nil {
		return domain.ThreadOrigins{}, domain.Unavailable(err)
	}
	return domain.OriginsShownTo(readings, actor), nil
}

func (s *Service) GetThreadCrew(ctx context.Context, actor domain.Actor, threadID int64) (*domain.ThreadCrew, error) {
	if s.stores.StructureOrigins == nil {
		return nil, nil
	}
	reading, err := s.stores.StructureOrigins.GetThreadCrew(ctx, threadID, actor.SessionID)
	if err != nil {
		return nil, domain.Unavailable(err)
	}
	return reading.ShownTo(actor), nil
}
