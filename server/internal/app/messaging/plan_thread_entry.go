package messaging

import (
	"context"

	"odea/server/internal/domain"
)

func (s *Service) planLetsIn(ctx context.Context, actor domain.Actor, threadID int64) (bool, error) {
	if s.stores.PlanThreadEntries == nil || actor.Kind != domain.ActorSession || actor.SessionID <= 0 {
		return false, nil
	}
	entry, found, err := s.stores.PlanThreadEntries.FindPlanThreadEntry(ctx, threadID, actor.SessionID)
	if err != nil {
		return false, domain.Unavailable(err)
	}
	return found && entry.LetsIn(actor), nil
}
