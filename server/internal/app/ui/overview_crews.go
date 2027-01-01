package ui

import (
	"context"

	"odea/server/internal/domain"
)

func (s *Service) OverviewCrews(ctx context.Context, actor domain.Actor, threadIDs, sessionIDs []int64) (domain.SeenCrews, error) {
	userID, _, err := requireUIActor(actor)
	if err != nil || s.stores.OverviewCrews == nil || len(threadIDs)+len(sessionIDs) == 0 {
		return domain.SeenCrews{}, err
	}
	crews, err := s.stores.OverviewCrews.ListOverviewCrews(ctx, userID, threadIDs, sessionIDs)
	if err != nil {
		return domain.SeenCrews{}, err
	}
	return domain.ShowCrews(actor, crews), nil
}
