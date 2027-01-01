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
	agreements, err := s.stores.StructureOrigins.ListOriginAgreements(ctx, threadID, actor.SessionID)
	if err != nil {
		return domain.ThreadOrigins{}, domain.Unavailable(err)
	}
	shown := domain.OriginsShownTo(readings, actor)
	shown.ShowAgreements(agreements, actor)
	return shown, nil
}
