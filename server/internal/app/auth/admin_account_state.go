package auth

import (
	"context"
	"fmt"

	"odea/server/internal/domain"
)

func (s *Service) SetAccountState(ctx context.Context, request domain.AccountStateRequest) (domain.AccountStanding, error) {
	var account domain.AccountStanding
	now := s.clock.Now().UTC()
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		accounts, err := s.stores.AccountStates.LockAccountStandings(txCtx, request.TargetUserID)
		if err != nil {
			return fmt.Errorf("lock account %d: %w", request.TargetUserID, err)
		}
		target, changed, err := domain.PlanAccountStateChange(request, accounts)
		if err != nil {
			return err
		}
		account = target
		if !changed {
			return nil
		}
		account.State = request.Next
		if err := s.stores.AccountStates.SetAccountState(txCtx, account.UserID, account.State); err != nil {
			return fmt.Errorf("set state of account %d: %w", account.UserID, err)
		}
		if account.State == domain.OrgAccountStateSuspended {
			if err := s.stores.AccountStates.DeleteAllUISessions(txCtx, account.UserID); err != nil {
				return fmt.Errorf("sign out account %d: %w", account.UserID, err)
			}
		}
		if err := s.stores.AccountStates.RecordAccountStateChange(txCtx, request.ActorUserID, account, now); err != nil {
			return fmt.Errorf("record state of account %d: %w", account.UserID, err)
		}
		return nil
	})
	if err != nil {
		return domain.AccountStanding{}, err
	}
	return account, nil
}
