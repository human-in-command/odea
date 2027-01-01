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

func (s *Service) settleEntrantWake(ctx context.Context, threadID, accountID int64, sessionID *int64) error {
	if s.stores.PlanThreadEntries == nil || sessionID == nil || *sessionID <= 0 {
		return nil
	}
	entry, found, err := s.stores.PlanThreadEntries.FindPlanThreadEntry(ctx, threadID, *sessionID)
	if err != nil || !found {
		return err
	}
	return s.stores.PlanThreadEntries.SettlePlanWake(ctx, threadID, entry.WakeRuleOf(accountID, *sessionID))
}
