package auth

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type AccountStates interface {
	LockAccountStandings(ctx context.Context, targetUserID int64) ([]domain.AccountStanding, error)
	SetAccountState(ctx context.Context, userID int64, state domain.OrgAccountState) error
	WithdrawAdministratorRight(ctx context.Context, userID int64) error
	DeleteAllUISessions(ctx context.Context, userID int64) error
	RecordAccountStateChange(ctx context.Context, actorUserID int64, account domain.AccountStanding, now time.Time) error
}
