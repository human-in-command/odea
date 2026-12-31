package launch

import (
	"context"
	"slices"
	"time"

	"odea/server/internal/app/toolaccounts"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (s *Service) retryLaunchOfUnusableKey(txCtx context.Context, actor domain.Actor, act domain.Action, cause string, now time.Time) (*domain.Action, error) {
	if !toolaccounts.IsSpawnActionType(act.Type) || act.State != domain.ActionStateRejected ||
		act.TargetToolAccountID == nil {
		return nil, nil
	}
	relief := isReliefLaunch(act.Parameters)
	if !relief && domain.ChoiceOfParams(act.Parameters) != domain.ChoiceOdea {
		return nil, nil
	}
	accounts, err := s.stores.ToolAccounts.ListToolAccountsByOwner(txCtx, actor.UserID)
	if err != nil {
		return nil, err
	}
	if !slices.ContainsFunc(accounts, func(acc domain.ToolAccount) bool {
		return acc.ID == *act.TargetToolAccountID && domain.KeyUnusable(acc)
	}) {
		return nil, nil
	}
	if relief {
		return s.relaunchRejectedRelief(txCtx, actor, act, cause, now)
	}
	return s.spawnChainRetry(txCtx, actor, act, apiv3.TurnFailureCredential, cause, now, nil)
}
