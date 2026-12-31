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
		act.TargetToolAccountID == nil || domain.ChoiceOfParams(act.Parameters) != domain.ChoiceOdea {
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
	return s.spawnChainRetry(txCtx, actor, act, apiv3.TurnFailureCredential, cause, now, nil)
}
