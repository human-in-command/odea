package apiv3

import "encoding/json"

// ChoiceState is the operator decision on a machine configuration item.
type ChoiceState string

// Choice states.
const (
	ChoiceStateConfirmed ChoiceState = "confirmed"
	ChoiceStateExcluded  ChoiceState = "excluded"
	ChoiceStateRemoved   ChoiceState = "removed"
)

// AllChoiceStates returns every choice state.
func AllChoiceStates() []ChoiceState {
	return []ChoiceState{ChoiceStateConfirmed, ChoiceStateExcluded, ChoiceStateRemoved}
}

// Valid reports whether s is one of the closed list.
func (s ChoiceState) Valid() bool {
	switch s {
	case ChoiceStateConfirmed, ChoiceStateExcluded, ChoiceStateRemoved:
		return true
	default:
		return false
	}
}

// CompatStatus is the compatibility status of an observed tool version.
type CompatStatus string

// Compatibility statuses matching the installations.compat_status schema constraint.
const (
	CompatStatusSupported        CompatStatus = "supported"
	CompatStatusUntestedNewer    CompatStatus = "untested_newer"
	CompatStatusUnsupportedOlder CompatStatus = "unsupported_older"
	CompatStatusUnknown          CompatStatus = "unknown"
)

// AllCompatStatuses returns every installation compatibility status.
func AllCompatStatuses() []CompatStatus {
	return []CompatStatus{
		CompatStatusSupported,
		CompatStatusUntestedNewer,
		CompatStatusUnsupportedOlder,
		CompatStatusUnknown,
	}
}

// Valid reports whether s is one of the closed list.
func (s CompatStatus) Valid() bool {
	switch s {
	case CompatStatusSupported, CompatStatusUntestedNewer, CompatStatusUnsupportedOlder, CompatStatusUnknown:
		return true
	default:
		return false
	}
}

// InstallationAccountStatus is the operational status of an account bound to
// an installation (installation_accounts.status).
type InstallationAccountStatus string

// Installation account statuses.
const (
	InstallationAccountStatusReady   InstallationAccountStatus = "ready"
	InstallationAccountStatusBusy    InstallationAccountStatus = "busy"
	InstallationAccountStatusOffline InstallationAccountStatus = "offline"
)

// AllInstallationAccountStatuses returns every installation account status.
func AllInstallationAccountStatuses() []InstallationAccountStatus {
	return []InstallationAccountStatus{
		InstallationAccountStatusReady,
		InstallationAccountStatusBusy,
		InstallationAccountStatusOffline,
	}
}

// Valid reports whether s is one of the closed list.
func (s InstallationAccountStatus) Valid() bool {
	switch s {
	case InstallationAccountStatusReady, InstallationAccountStatusBusy, InstallationAccountStatusOffline:
		return true
	default:
		return false
	}
}

// QuotaReliability is the reliability level of a quota window reading.
type QuotaReliability string

// Quota reliability levels.
const (
	QuotaReliabilityOfficial QuotaReliability = "official"
	QuotaReliabilityObserved QuotaReliability = "observed"
	QuotaReliabilityAssumed  QuotaReliability = "assumed"
)

// AllQuotaReliabilities returns every quota reliability level.
func AllQuotaReliabilities() []QuotaReliability {
	return []QuotaReliability{
		QuotaReliabilityOfficial,
		QuotaReliabilityObserved,
		QuotaReliabilityAssumed,
	}
}

// Valid reports whether r is one of the closed list.
func (r QuotaReliability) Valid() bool {
	switch r {
	case QuotaReliabilityOfficial, QuotaReliabilityObserved, QuotaReliabilityAssumed:
		return true
	default:
		return false
	}
}

// ConnectorChoices groups the owner's machine configuration choices by kind.
type ConnectorChoices struct {
	Tools        map[string]ChoiceState `json:"tools"`
	Roots        map[string]ChoiceState `json:"roots"`
	ToolAccounts map[string]ChoiceState `json:"tool_accounts"`
	Repositories map[string]ChoiceState `json:"repositories"`
	TrustedRoots map[string]ChoiceState `json:"trusted_roots"`
	GlobalMCPs   map[string]ChoiceState `json:"global_mcps,omitempty"`
}

// InstallationAccount is one account bound to a tool installation on a machine.
type InstallationAccount struct {
	ToolAccountID  int64                      `json:"tool_account_id"`
	Models         json.RawMessage            `json:"models"`
	MaxSlots       *int                       `json:"max_slots"`
	AvailableSlots *int                       `json:"available_slots"`
	Available      *bool                      `json:"available"`
	Status         *InstallationAccountStatus `json:"status"`
	Warm           *bool                      `json:"warm"`
	MeasuredAt     *string                    `json:"measured_at"`
}

// Installation is the wire representation of a tool installation on a machine.
type Installation struct {
	ID               int64                  `json:"id"`
	MachineID        int64                  `json:"machine_id"`
	Machine          string                 `json:"machine"`
	Tool             string                 `json:"tool"`
	Version          *string                `json:"version"`
	ToolAccountID    *int64                 `json:"tool_account_id"`
	Capabilities     json.RawMessage        `json:"capabilities"`
	MeasuredAt       *string                `json:"measured_at"`
	TestedMinVersion *string                `json:"tested_min_version"`
	TestedMaxVersion *string                `json:"tested_max_version"`
	CompatStatus     CompatStatus           `json:"compat_status"`
	Accounts         *[]InstallationAccount `json:"accounts,omitempty"`
}

// ConnectorConfigResponse is returned by GET /api/v3/connector/config.
type ConnectorConfigResponse struct {
	Machine        string                 `json:"machine"`
	Account        string                 `json:"account"`
	Version        string                 `json:"version"`
	Tools          map[string]ChoiceState `json:"tools"`
	Roots          map[string]ChoiceState `json:"roots"`
	ToolAccounts   map[string]ChoiceState `json:"tool_accounts"`
	Repositories   map[string]ChoiceState `json:"repositories"`
	TrustedRoots   map[string]ChoiceState `json:"trusted_roots"`
	GlobalMCPs     map[string]ChoiceState `json:"global_mcps,omitempty"`
	Choices        ConnectorChoices       `json:"choices"`
	Folders        []string               `json:"folders"`
	Installations  []Installation         `json:"installations"`
	PublicationKey string                 `json:"publication_key"`
	ServedVersion  string                 `json:"served_version"`
	Timezone       string                 `json:"timezone,omitempty"`
	Confirmed      bool                   `json:"confirmed"`

	ManagedAccounts []ManagedAccount `json:"managed_accounts,omitempty"`
}

// ConnectorInstallationsResponse is returned by PUT /api/v3/connector/installations.
type ConnectorInstallationsResponse struct {
	Installations []Installation `json:"installations"`
	Items         []Installation `json:"items"`
}

// QuotaWindow is a single measured quota window for a tool account and scope.
type QuotaWindow struct {
	ID            int64            `json:"id"`
	ToolAccountID int64            `json:"tool_account_id"`
	Scope         string           `json:"scope"`
	Window        string           `json:"window"`
	WindowName    string           `json:"window_name"`
	Utilization   *float64         `json:"utilization"`
	ResetsAt      *string          `json:"resets_at"`
	MeasuredAt    string           `json:"measured_at"`
	Source        string           `json:"source"`
	Reliability   QuotaReliability `json:"reliability"`
	Machine       *string          `json:"machine"`
	Level         *QuotaLevel      `json:"level,omitempty"`
	Used          *float64         `json:"used,omitempty"`
	Limit         *float64         `json:"limit,omitempty"`
}

// ToolAccountSaved is one saved tool account entry returned by
// PUT /api/v3/connector/tool-accounts.
type ToolAccountSaved struct {
	ID         int64         `json:"id"`
	Provider   string        `json:"provider"`
	Label      string        `json:"label"`
	Quotas     []QuotaWindow `json:"quotas"`
	NextReadAt *string       `json:"next_read_at"`
	Error      *string       `json:"error"`
}

// PutToolAccountsResponse is returned by PUT /api/v3/connector/tool-accounts.
type PutToolAccountsResponse struct {
	ToolAccounts []ToolAccountSaved `json:"tool_accounts"`
}

// OutOfCreditResponse is returned by POST /api/v3/connector/out-of-credit.
type OutOfCreditResponse struct {
	Recorded         bool   `json:"recorded"`
	Provider         string `json:"provider"`
	Scope            string `json:"scope"`
	Window           string `json:"window"`
	SessionID        *int64 `json:"session_id"`
	AutoSwitch       bool   `json:"auto_switch_on_unavailable"`
	FailoverEligible bool   `json:"failover_eligible"`
}

// TurnFailureResponse is returned by POST /api/v3/connector/turn-failures.
type TurnFailureResponse struct {
	// Whether a line was written in a thread.
	Said bool `json:"said"`
	// The session had worked; report again if its wake-ups fail too.
	Wait bool `json:"wait"`
}

// TurnSuccessResponse is returned by POST /api/v3/connector/turn-success.
type TurnSuccessResponse struct {
	OK bool `json:"ok"`
}

// CommandUsageAcceptedResponse is returned by POST /api/v3/connector/usage.
type CommandUsageAcceptedResponse struct {
	Accepted int `json:"accepted"`
}
