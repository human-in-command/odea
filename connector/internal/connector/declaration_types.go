package connector

import (
	"encoding/json"

	"odea/connector/internal/contract"
	"odea/shared/apiv3"
)

type (
	PresentCapability         = apiv3.PresentCapability
	OrderedCapabilities       = apiv3.CapabilityBlock[*OrderedMap[PresentCapability], *OrderedMap[string]]
	MachineDeclarationPayload = OrderedCapabilities
	CatalogModelEntry         = apiv3.DeclaredModel
	DeclarationRepo           = apiv3.DeclaredRepository
	DeclarationGap            = apiv3.DeclaredGap
	DeclarationConnectorInfo  = apiv3.DeclaredConnector
)

type InstallationAccountPayload struct {
	Provider       string `json:"provider"`
	AccountKey     string `json:"account_key"`
	AccountLabel   string `json:"account_label"`
	AccountType    string `json:"account_type"`
	BillingTier    string `json:"billing_tier,omitempty"`
	Models         []any  `json:"models,omitempty"`
	Available      *bool  `json:"available,omitempty"`
	Status         string `json:"status,omitempty"`
	Warm           *bool  `json:"warm,omitempty"`
	MaxSlots       *int   `json:"max_slots,omitempty"`
	AvailableSlots *int   `json:"available_slots,omitempty"`
}

type DeclarationInstallation struct {
	Tool    string  `json:"tool"`
	Version *string `json:"version"`
	State   *string `json:"state"`
	OrderedCapabilities
	Repositories     []DeclarationRepo            `json:"repositories"`
	Permission       string                       `json:"permission"`
	PermissionEffect apiv3.PermissionEffect       `json:"permission_effect,omitempty"`
	Models           []any                        `json:"models"`
	Stale            []StaleDeclarationEntry      `json:"stale"`
	Gaps             []DeclarationGap             `json:"gaps"`
	Subscription     string                       `json:"subscription,omitempty"`
	Provider         string                       `json:"provider,omitempty"`
	Accounts         []InstallationAccountPayload `json:"accounts,omitempty"`
	MCP              *apiv3.InstallationMCP       `json:"mcp,omitempty"`
	LaunchConsent    *apiv3.LaunchConsent         `json:"launch_consent,omitempty"`
	TestedMinVersion *string                      `json:"tested_min_version,omitempty"`
	TestedMaxVersion *string                      `json:"tested_max_version,omitempty"`
	CompatStatus     apiv3.CompatStatus           `json:"compat_status,omitempty"`
	VersionMajor     string                       `json:"version_major,omitempty"`
	UntestedMajor    bool                         `json:"untested_major,omitempty"`
	InstalledMajors  []DeclarationInstalledMajor  `json:"installed_majors,omitempty"`

	// ParallelAccounts: whether the tool runs several accounts at once on this
	// machine. Always sent, so that an absent fact means an old connector.
	ParallelAccounts *bool `json:"parallel_accounts,omitempty"`

	AcceptedAccess *[]apiv3.AcceptedAccess `json:"accepted_access,omitempty"`

	ManagedAccounts []apiv3.ManagedAccountModels `json:"managed_accounts,omitempty"`

	AvailableVersion   *string `json:"available_version,omitempty"`
	AvailableCheckedAt *string `json:"available_checked_at,omitempty"`

	NewerMajor *contract.NewerMajor `json:"newer_major,omitempty"`
}

type DeclarationBodyPayload struct {
	Contract      int                       `json:"contract"`
	Connector     DeclarationConnectorInfo  `json:"connector"`
	Machine       MachineDeclarationPayload `json:"machine"`
	Roots         []string                  `json:"roots"`
	Inventory     *InventoryView            `json:"inventory"`
	Installations []DeclarationInstallation `json:"installations"`
	System        json.Marshaler            `json:"system"`
	// Absent when config.json has no `allowed_global_mcps` key (no audit from the file); `[]` when it is
	// present and empty.
	LocalAllowedGlobalMCPs *[]string            `json:"local_allowed_global_mcps,omitempty"`
	Scopes                 *apiv3.MachineScopes `json:"scopes,omitempty"`
	Linger                 apiv3.LingerState    `json:"linger,omitempty"`
}

type LaunchedData struct {
	Job        string `json:"job"`
	Name       string `json:"name"`
	Via        string `json:"via"`
	SessionKey string `json:"session_key,omitempty"`
	PID        int    `json:"pid,omitempty"`
	URL        string `json:"url,omitempty"`
}

type TreeEntryView struct {
	Name       string `json:"name"`
	Path       string `json:"path"`
	Repository bool   `json:"repository"`
	ToApprove  *bool  `json:"to_approve,omitempty"`
}

type TreeView struct {
	Path       *string         `json:"path"`
	Parent     *string         `json:"parent"`
	Entries    []TreeEntryView `json:"entries"`
	Truncated  bool            `json:"truncated"`
	Repository bool            `json:"repository"`
	ToApprove  *bool           `json:"to_approve,omitempty"`
}
