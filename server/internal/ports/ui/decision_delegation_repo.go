package ui

import (
	"context"
	"time"
)

type DecisionDelegationRepository interface {
	ListDecisionDelegations(ctx context.Context, ownerUserID int64) ([]DecisionDelegationViewRow, error)
	GetDecisionDelegation(ctx context.Context, ownerUserID, delegationID int64) (DecisionDelegationViewRow, error)
	CreateDecisionDelegationTx(ctx context.Context, params CreateDecisionDelegationParams) (int64, error)
	UpdateDecisionDelegationTx(ctx context.Context, params UpdateDecisionDelegationParams) error
	WithdrawDecisionDelegationTx(ctx context.Context, ownerUserID, delegationID int64, now time.Time) (bool, error)
	AcceptDelegatedFreeToolTx(ctx context.Context, params DelegatedFreeToolTxParams, decide DelegatedFreeToolDecider) (DelegatedFreeToolWriteResult, error)
}
