package auth

import (
	"context"
	"encoding/json"
	"fmt"

	"odea/server/internal/domain"
)

type AdministratorWithdrawalRequest struct {
	Withdrawal  domain.AdministratorWithdrawal
	ActorLogin  string
	CurrentCode string
	RemoteIP    string
	UserAgent   string
}

func (s *Service) WithdrawAdministrator(ctx context.Context, request AdministratorWithdrawalRequest) (domain.AccountStanding, error) {
	actorUserID := request.Withdrawal.ActorUserID
	if err := s.VerifyUserCode(ctx, actorUserID, request.ActorLogin, request.CurrentCode, request.RemoteIP, request.UserAgent); err != nil {
		return domain.AccountStanding{}, err
	}
	now := s.clock.Now().UTC()
	var account domain.AccountStanding
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		accounts, err := s.stores.AccountStates.LockAccountStandings(txCtx, request.Withdrawal.TargetUserID)
		if err != nil {
			return fmt.Errorf("lock account %d: %w", request.Withdrawal.TargetUserID, err)
		}
		target, changed, err := domain.PlanAdministratorWithdrawal(request.Withdrawal, accounts)
		if err != nil {
			return err
		}
		account = target
		account.PlatformAdmin = false
		if !changed {
			return nil
		}
		if err := s.stores.AccountStates.WithdrawAdministratorRight(txCtx, account.UserID); err != nil {
			return fmt.Errorf("withdraw administrator right %d: %w", account.UserID, err)
		}
		details, err := json.Marshal(setupAuditDetails{Login: account.Login})
		if err != nil {
			return fmt.Errorf("marshal withdrawal details: %w", err)
		}
		return s.stores.Provisioning.RecordAdminEntries(txCtx, []domain.AuditLogEntry{{
			At: now, ActorKind: domain.AuditActorUser, ActorUserID: &actorUserID,
			Action: string(domain.AuditActionAdministratorWithdraw), ObjectType: "user", ObjectID: &account.UserID, Details: details,
		}})
	})
	if err != nil {
		return domain.AccountStanding{}, err
	}
	return account, nil
}
