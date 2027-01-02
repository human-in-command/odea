package ui

import (
	"context"
	"errors"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (s *Service) OverviewCrews(ctx context.Context, actor domain.Actor, threadIDs, sessionIDs, ownedSessionIDs []int64) (map[int64]*apiv3.ThreadCrew, map[int64]*apiv3.ThreadStructureSeat, map[int64]*apiv3.StructureOrigin, error) {
	userID, _, err := requireUIActor(actor)
	if err != nil {
		return nil, nil, nil, err
	}
	var byThread map[int64]*apiv3.ThreadCrew
	var seatBySession map[int64]*apiv3.ThreadStructureSeat
	var crewsErr error
	if s.stores.OverviewCrews != nil && len(threadIDs)+len(sessionIDs) > 0 {
		var crews []domain.ThreadCrew
		crews, crewsErr = s.stores.OverviewCrews.ListOverviewCrews(ctx, userID, threadIDs, sessionIDs)
		byThread, seatBySession = domain.ShowCrews(actor, crews)
	}
	var originsBySession map[int64]*apiv3.StructureOrigin
	var originsErr error
	if s.stores.SessionOrigins != nil && len(ownedSessionIDs) > 0 {
		var readings map[int64]domain.SessionOriginReading
		readings, originsErr = s.stores.SessionOrigins.ListSessionLaunchOrigins(ctx, ownedSessionIDs, 0)
		if originsErr == nil {
			originsBySession = make(map[int64]*apiv3.StructureOrigin, len(readings))
			for sessionID, reading := range readings {
				if origin := reading.ShownTo(actor).Shown(); origin != nil {
					originsBySession[sessionID] = origin
				}
			}
		}
	}
	return byThread, seatBySession, originsBySession, errors.Join(crewsErr, originsErr)
}
