package ui

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type AttachToolAccountParams struct {
	OwnerUserID     int64
	SourceAccountID int64
	SourceKey       string
	TargetAccountID int64
	SetAt           time.Time
	SetByUser       string
}

type SetToolAccountBillingTierParams struct {
	OwnerUserID  int64
	AccountID    int64
	NextOverride domain.BillingTier
	Now          time.Time
}

type SetToolAccountBillingTierResult struct {
	AccountID     int64
	DetectedTier  domain.BillingTier
	Override      domain.BillingTier
	EffectiveTier domain.BillingTier
	OverrideAt    *time.Time
}

type SetToolAccountSuspendedParams struct {
	OwnerUserID int64
	AccountID   int64
	State       string
	DecidedAt   time.Time
	DecidedBy   string
}

type ToolAccountActionsRepository interface {
	GetToolAccountKeyAndProvider(ctx context.Context, accountID, ownerUserID int64) (key string, provider string, err error)
	GetToolAccountProvider(ctx context.Context, accountID, ownerUserID int64) (string, error)
	AttachToolAccountAlias(ctx context.Context, params AttachToolAccountParams) (machineName string, err error)
	DetachToolAccountAlias(ctx context.Context, ownerUserID, accountID int64, machine string) error
	SetToolAccountSuspendedChoice(ctx context.Context, params SetToolAccountSuspendedParams) error
	EndToolAccount(ctx context.Context, params EndToolAccountParams) (EndToolAccountResult, error)
}

type ToolAccountPreferencesRepository interface {
	SetToolAccountChoice(ctx context.Context, accountID int64, kind, state string, decidedAt time.Time, decidedBy string) error
	GetToolAccountCandidate(ctx context.Context, accountID, ownerUserID int64) (domain.ToolAccount, error)
	ListParallelToolAccounts(ctx context.Context, ownerUserID, excludeAccountID int64, normTool string) ([]domain.ToolAccount, error)
	UpdateToolAccountPreferredTool(ctx context.Context, accountID, ownerUserID int64, preferredTool string) error
	SetToolAccountKeyTerms(ctx context.Context, accountID, ownerUserID int64, terms domain.KeyTerms) error
	SetToolAccountBillingTier(ctx context.Context, params SetToolAccountBillingTierParams) (SetToolAccountBillingTierResult, error)
}

type ToolAccountModeRepository interface {
	ListToolAccountsByOwner(ctx context.Context, ownerUserID int64) ([]domain.ToolAccount, error)
	ListQuotasByOwner(ctx context.Context, ownerUserID int64) ([]domain.QuotaWindow, error)
}

type ToolAccountCacheTTLRepository interface {
	ListToolAccountConnectedTools(ctx context.Context, accountID, ownerUserID int64) ([]string, error)
	UpdateToolAccountPromptCacheTTL(ctx context.Context, accountID, ownerUserID int64, ttl string) error
}
