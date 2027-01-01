package ui

import (
	"context"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (s *Service) OverviewCrews(ctx context.Context, actor domain.Actor, threadIDs, sessionIDs []int64) (map[int64]*apiv3.ThreadCrew, map[int64]*apiv3.ThreadStructureSeat, error) {
	userID, _, err := requireUIActor(actor)
	if err != nil || s.stores.OverviewCrews == nil || len(threadIDs)+len(sessionIDs) == 0 {
		return nil, nil, err
	}
	crews, err := s.stores.OverviewCrews.ListOverviewCrews(ctx, userID, threadIDs, sessionIDs)
	byThread, seatBySession := domain.ShowCrews(actor, crews)
	return byThread, seatBySession, err
}
