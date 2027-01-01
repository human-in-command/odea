package connector

import (
	"encoding/json"

	"odea/connector/internal/contract"
	"odea/shared/apiv3"
)

// The pieces of a declaration the server reads are the shared types.
type (
	// PresentCapability describes a supported capability in an ordered declaration.
	PresentCapability = apiv3.PresentCapability
	// OrderedCapabilities is a declaration block in the order of the vocabulary.
	OrderedCapabilities = apiv3.CapabilityBlock[*OrderedMap[PresentCapability], *OrderedMap[string]]
	// MachineDeclarationPayload groups machine capabilities for installation declarations.
	MachineDeclarationPayload = OrderedCapabilities
	// CatalogModelEntry is the described form of a model entry when label/default/window is set.
	CatalogModelEntry = apiv3.DeclaredModel
	// DeclarationRepo describes a discovered repository on an installation declaration.
	DeclarationRepo = apiv3.DeclaredRepository
	// DeclarationGap describes an adapter gap on an installation declaration.
	DeclarationGap = apiv3.DeclaredGap
	// DeclarationConnectorInfo identifies the connector binary version and fingerprint.
	DeclarationConnectorInfo = apiv3.DeclaredConnector
)

// InstallationAccountPayload is an account entry under an installation declaration.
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

// DeclarationInstallation is a tool entry in PUT /api/v3/connector/installations.
type DeclarationInstallation struct {
	Tool    string  `json:"tool"`
	Version *string `json:"version"`
	State   *string `json:"state"`
	OrderedCapabilities
	Repositories []DeclarationRepo            `json:"repositories"`
	Permission   string                       `json:"permission"`
	Models       []any                        `json:"models"`
	Stale        []StaleDeclarationEntry      `json:"stale"`
	Gaps         []DeclarationGap             `json:"gaps"`
	Subscription string                       `json:"subscription,omitempty"`
	Provider     string                       `json:"provider,omitempty"`
	Accounts     []InstallationAccountPayload `json:"accounts,omitempty"`
	MCP          *apiv3.InstallationMCP       `json:"mcp,omitempty"`
	// Absent: nothing to consent to, or it cannot be told.
	LaunchConsent *apiv3.LaunchConsent `json:"launch_consent,omitempty"`
	// The tool's declared tested range and the status of the installed version
	// against it. They are all absent when the tool declares no range.
	TestedMinVersion *string            `json:"tested_min_version,omitempty"`
	TestedMaxVersion *string            `json:"tested_max_version,omitempty"`
	CompatStatus     apiv3.CompatStatus `json:"compat_status,omitempty"`
	VersionMajor     string             `json:"version_major,omitempty"`
	UntestedMajor    bool               `json:"untested_major,omitempty"`

	// ParallelAccounts: whether the tool runs several accounts at once on this
	// machine. Always sent, so that an absent fact means an old connector.
	ParallelAccounts *bool `json:"parallel_accounts,omitempty"`

	AcceptedAccess *[]apiv3.AcceptedAccess `json:"accepted_access,omitempty"`

	ManagedAccounts []apiv3.ManagedAccountModels `json:"managed_accounts,omitempty"`

	AvailableVersion   *string `json:"available_version,omitempty"`
	AvailableCheckedAt *string `json:"available_checked_at,omitempty"`

	NewerMajor *contract.NewerMajor `json:"newer_major,omitempty"`
}

// DeclarationBodyPayload is the typed body sent to PUT /api/v3/connector/installations.
type DeclarationBodyPayload struct {
	Contract      int                       `json:"contract"`
	Connector     DeclarationConnectorInfo  `json:"connector"`
	Machine       MachineDeclarationPayload `json:"machine"`
	Roots         []string                  `json:"roots"`
	Inventory     *InventoryView            `json:"inventory"`
	Installations []DeclarationInstallation `json:"installations"`
	System        json.Marshaler            `json:"system"`
	// LocalAllowedGlobalMCPs: the machine's own `allowed_global_mcps` list from
	// config.json, so Odea shows it next to its decisions. Absent when the key is
	// absent (no audit from the file); `[]` when present and empty.
	LocalAllowedGlobalMCPs *[]string `json:"local_allowed_global_mcps,omitempty"`
	// Scopes: the systemd scopes no living session owns.
	Scopes *apiv3.MachineScopes `json:"scopes,omitempty"`
}

// LaunchedData is the typed result data returned after launching a session.
type LaunchedData struct {
	Job        string `json:"job"`
	Name       string `json:"name"`
	Via        string `json:"via"`
	SessionKey string `json:"session_key,omitempty"`
	PID        int    `json:"pid,omitempty"`
	URL        string `json:"url,omitempty"`
}

// TreeEntryView is an entry in a browsed directory tree result.
type TreeEntryView struct {
	Name       string `json:"name"`
	Path       string `json:"path"`
	Repository bool   `json:"repository"`
	ToApprove  *bool  `json:"to_approve,omitempty"`
}

// TreeView is the typed result data returned for a browse action.
type TreeView struct {
	Path       *string         `json:"path"`
	Parent     *string         `json:"parent"`
	Entries    []TreeEntryView `json:"entries"`
	Truncated  bool            `json:"truncated"`
	Repository bool            `json:"repository"`
	ToApprove  *bool           `json:"to_approve,omitempty"`
}
