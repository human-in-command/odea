package machines

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// OverviewMachineRow is the machine projection read for GET /api/v3/machines.
type OverviewMachineRow struct {
	ID                int64
	Name              string
	Kind              string
	System            []byte
	Capabilities      []byte
	OwnerUserID       int64
	OwnerLogin        string
	LaunchesElsewhere bool
}

// MachineInventoryChoiceRow is one inventory_choices decision for a machine.
type MachineInventoryChoiceRow struct {
	MachineID     int64
	Kind          string
	Key           string
	State         string
	DecidedAt     time.Time
	DecidedBy     string
	RequestedAt   *time.Time
	RequestedName *string
}

// MachineIgnoredRepoRow is one ignored repository key for a machine.
type MachineIgnoredRepoRow struct {
	MachineID int64
	Key       string
}

// OverviewToolAccountChoiceRow is a tool_account_choices row for manual_only, suspended, or auto_pick.
type OverviewToolAccountChoiceRow struct {
	ToolAccountID int64
	Kind          string
	State         string
}

// OverviewQuotaRow is one quota window row for GET /api/v3/machines.
type OverviewQuotaRow struct {
	ToolAccountID int64
	Scope         string
	WindowName    string
	Utilization   *float64
	ResetsAt      *time.Time
	MeasuredAt    time.Time
	Source        string
	Reliability   string
	Machine       *string
}

// OverviewAccountAliasRow is one tool_account_aliases row.
type OverviewAccountAliasRow struct {
	ToolAccountID int64
	Machine       string
	SetAt         time.Time
	SetByUser     string
}

// OverviewToolAccountRow is one tool_accounts row for GET /api/v3/machines.
type OverviewToolAccountRow struct {
	ID                    int64
	OwnerUserID           int64
	Provider              string
	Label                 string
	Type                  string
	BillingTier           domain.BillingTier
	BillingTierOverride   domain.BillingTier
	BillingTierOverrideAt *time.Time
	PreferredTool         string
	PromptCacheTTL        domain.CacheWriteTTL
	UnusedCredit          domain.UnusedCredit
	AtZero                domain.AtZero
	AccessMode            domain.AccessMode
	CredentialCustody     domain.CredentialCustody
	CredentialState       domain.CredentialState
	Key                   string
	Capabilities          []byte
	CreatedAt             time.Time
}

// MachineTokenActivityRow summarizes token liveness and revocation for a machine.
type MachineTokenActivityRow struct {
	LastUsedAt *time.Time
	AccessCut  bool
}

// OverviewInstallationRow is one installation row for a machine.
type OverviewInstallationRow struct {
	ID               int64
	Tool             string
	Version          *string
	ToolAccountID    *int64
	Capabilities     []byte
	LaunchConsent    *domain.LaunchConsent
	MeasuredAt       *time.Time
	TestedMinVersion *string
	TestedMaxVersion *string
	CompatStatus     string

	AvailableVersion   *string
	AvailableCheckedAt *time.Time
	UpdateActionID     *int64
	UpdateState        string
	UpdateCause        string
	UpdateVersionAfter string
}

// OverviewMachineSessionRow is one open session row for a machine.
type OverviewMachineSessionRow struct {
	SessionID       int64
	Code            string
	Role            string
	AgentName       string
	Handle          string
	AgentType       string
	Adapter         string
	Repo            string
	StartedAt       time.Time
	LastSeenAt      time.Time
	WakeMode        domain.WakeMode
	ToolAccountID   *int64
	AccountProvider string
	AccountLabel    string
	Shell           *string
	Model           *string
	Capabilities    []byte
	Deliverer       *string
	HeartbeatAt     *time.Time
	ContextUsed     *int
	ContextMax      *int
	Nature          *string
	MetricState     *string
	MetricReason    *string
	MeasuredAt      *time.Time
	MeasuredFor     *time.Time
}

// Overview reads the machine rows of the overview projection.
type Overview interface {
	ListOverviewMachines(ctx context.Context, userID int64) ([]OverviewMachineRow, error)
	ListMachineConfirmedRoots(ctx context.Context, machineID int64) ([]string, error)
	GetMachineTokenActivity(ctx context.Context, machineID int64) (MachineTokenActivityRow, error)
	ListMachineOverviewInstallations(ctx context.Context, machineID int64) ([]OverviewInstallationRow, error)
	ListMachineOpenSessions(ctx context.Context, machineID int64, machineName string) ([]OverviewMachineSessionRow, error)
}

// OverviewInventory reads the repository decisions of the overview projection.
type OverviewInventory interface {
	ListMachineInventoryChoices(ctx context.Context, machineIDs []int64) ([]MachineInventoryChoiceRow, error)
	ListMachineIgnoredRepos(ctx context.Context, machineIDs []int64) ([]MachineIgnoredRepoRow, error)
}

// OverviewAccounts reads the tool accounts of the overview projection.
type OverviewAccounts interface {
	ListOverviewToolAccountChoices(ctx context.Context, userID int64) ([]OverviewToolAccountChoiceRow, error)
	ListOverviewQuotas(ctx context.Context, userID int64) ([]OverviewQuotaRow, error)
	ListOverviewToolAccountAliases(ctx context.Context, userID int64) ([]OverviewAccountAliasRow, error)
	ListOverviewToolAccounts(ctx context.Context, userID int64) ([]OverviewToolAccountRow, error)
}
