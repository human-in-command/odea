package ui

import (
	"context"
	"slices"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
	"odea/shared/apiv3"
)

func (s *Service) SetToolAccountMode(ctx context.Context, actor domain.Actor, accountID int64, mode apiv3.SubscriptionMode) error {
	userID, _, err := requireUIActor(actor)
	if err != nil {
		return err
	}
	if !mode.Valid() {
		return domain.InvalidInput(apiv3.CodeInvalidField, "mode is not valid.", "Send auto, manual or suspended.")
	}
	return s.stores.Tx.WithinTx(ctx, func(ctx context.Context) error {
		return s.applyToolAccountMode(ctx, actor, userID, accountID, mode)
	})
}

func (s *Service) applyToolAccountMode(ctx context.Context, actor domain.Actor, userID, accountID int64, mode apiv3.SubscriptionMode) error {
	accounts, err := s.stores.ToolAccountModes.ListToolAccountsByOwner(ctx, userID)
	if err != nil {
		return err
	}
	found := slices.IndexFunc(accounts, func(account domain.ToolAccount) bool { return account.ID == accountID })
	if found < 0 {
		return domain.NotFound(apiv3.CodeNotFound, "Tool account not found.", "Verify account_id.")
	}
	quotas, err := s.stores.ToolAccountModes.ListQuotasByOwner(ctx, userID)
	if err != nil {
		return err
	}
	now := s.clock.Now().UTC()
	facts := domain.SubscriptionModeFacts{Account: accounts[found], Quotas: quotas, Now: now}
	for _, write := range facts.ChoiceWrites(mode) {
		if write.Kind == domain.ChoiceSuspended {
			err = s.stores.ToolAccountActions.SetToolAccountSuspendedChoice(ctx, uiports.SetToolAccountSuspendedParams{
				OwnerUserID: userID, AccountID: accountID, State: choiceState(write.Enabled),
				DecidedAt: now, DecidedBy: actorDecider(actor),
			})
		} else {
			err = s.stores.ToolAccountPrefs.SetToolAccountChoice(ctx, accountID, write.Kind, choiceState(write.Enabled), now, actorDecider(actor))
		}
		if err != nil {
			return err
		}
	}
	return nil
}
