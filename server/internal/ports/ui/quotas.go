package ui

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// UIQuotaAccountRow holds a tool account row and choice flags for /api/v3/ui/quotas.
type UIQuotaAccountRow struct {
	ID                    int64
	Provider              string
	Label                 string
	Type                  domain.ToolAccountType
	BillingTier           domain.BillingTier
	BillingTierOverride   domain.BillingTier
	BillingTierOverrideAt *time.Time
	PreferredTool         string
	PromptCacheTTL        domain.CacheWriteTTL
	Key                   string
	CapabilitiesRaw       []byte
	ManualOnly            bool
	Suspended             bool
	AutoPickState         string
	Allowances            []domain.SubscriptionAllowance
	Marks                 AccountMarks
	ToolChoices           map[string][]domain.InventoryChoice
	AccessMode            domain.AccessMode
	CredentialCustody     domain.CredentialCustody
	CredentialState       domain.CredentialState
	CredentialFingerprint string
	CredentialUpdatedAt   *time.Time
	KeyEntrustment        *UIQuotaKeyEntrustment
	ShareRead             bool
	Shareless             bool
	UnusedCredit          domain.UnusedCredit
	AtZero                domain.AtZero
}

type UIQuotaMachineRow struct {
	MachineID      int64
	Name           string
	LastActivityAt *time.Time
	Installations  []domain.Installation
	Observed       []domain.MachineAccountAccess
	Choices        []domain.InventoryChoice
}

// UIQuotaWindowRow holds a current quota reading row for /api/v3/ui/quotas.
type UIQuotaWindowRow struct {
	ToolAccountID int64
	Scope         string
	WindowName    string
	Utilization   *float64
	ResetsAt      *time.Time
	MeasuredAt    time.Time
	Source        string
	Reliability   string
	Machine       *string
	Used          *float64
	Limit         *float64
}

// UIQuotaHistoryRow holds a historical quota reading row for /api/v3/ui/quotas/history.
type UIQuotaHistoryRow struct {
	ToolAccountID int64
	Scope         string
	WindowName    string
	Utilization   *float64
	ResetsAt      *time.Time
	MeasuredAt    time.Time
}

// UIQuotaSeriesRow holds a slope/gap-filtered quota history point for /api/v3/ui/quotas/forecast.
type UIQuotaSeriesRow struct {
	ToolAccountID  int64
	Scope          string
	WindowName     string
	Utilization    float64
	ResetsAt       *time.Time
	MeasuredAt     time.Time
	MeasuredBefore *time.Time
}

// UIQuotasRepository reads operator tool accounts, quota windows, history, and forecast series.
type UIQuotasRepository interface {
	ListUIQuotaAccounts(ctx context.Context, userID int64) ([]UIQuotaAccountRow, error)
	ListUIQuotaWindows(ctx context.Context, userID int64) ([]UIQuotaWindowRow, error)
	ListUIQuotaMachines(ctx context.Context, userID int64) ([]UIQuotaMachineRow, error)
	ListUIQuotaHistory(ctx context.Context, userID int64, since time.Time) ([]UIQuotaHistoryRow, error)
	ListUIQuotaForecastSeries(ctx context.Context, userID int64, since time.Time, staleAfter time.Duration) ([]UIQuotaSeriesRow, error)
}
