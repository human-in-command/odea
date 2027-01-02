package apiv3

import "encoding/json"

// MachineSystem is the OS/arch metadata carried inside MachineOverview.System.
type MachineSystem struct {
	OS      string `json:"os"`
	Version string `json:"version"`
	Arch    string `json:"arch"`
}

// InstallationModel is one declared model entry in an installation's model catalog.
type InstallationModel struct {
	ID      string          `json:"id"`
	Default *bool           `json:"default,omitempty"`
	Window  json.RawMessage `json:"window,omitempty"`
}

// ModelDescription carries the server-side ranking metadata for a declared model.
type ModelDescription struct {
	Rank int `json:"rank"`
}

// QuotaReadable is the structured "quota_readable" verdict of an account.
type QuotaReadable struct {
	State  CapabilityAnswerState `json:"state"`
	Code   *QuotaReadCode        `json:"code"`
	Reason *string               `json:"reason"`
}

// OverviewQuota is one quota window in the machines overview tool accounts section.
type OverviewQuota struct {
	Scope       string   `json:"scope"`
	Window      string   `json:"window"`
	Utilization *float64 `json:"utilization"`
	Unit        string   `json:"unit"`
	ResetsAt    *string  `json:"resets_at"`
	MeasuredAt  string   `json:"measured_at"`
	Source      string   `json:"source"`
	Reliability string   `json:"reliability"`
	Official    bool     `json:"official"`
	Machine     string   `json:"machine"`
}

// OverviewAlias describes a machine alias attached to a tool account.
type OverviewAlias struct {
	Machine string `json:"machine"`
	SetAt   string `json:"set_at"`
	SetBy   string `json:"set_by"`
}

// ToolAccountMachineEntry describes how a tool account is seen on one machine.
type ToolAccountMachineEntry struct {
	Machine   string           `json:"machine"`
	Tools     []string         `json:"tools"`
	SeenAt    *string          `json:"seen_at"`
	Error     *string          `json:"error"`
	ErrorCode *QuotaReadCode   `json:"error_code"`
	State     ToolAccountState `json:"state"`
	Attached  bool             `json:"attached"`
}

type OverviewAttachSuggestion struct {
	TargetID      int64  `json:"target_id"`
	MatchedScope  string `json:"matched_scope"`
	MatchedWindow string `json:"matched_window"`
}

// OverviewToolAccount is one tool account entry in GET /api/v3/machines.
type OverviewToolAccount struct {
	ID                    int64                      `json:"id"`
	Provider              string                     `json:"provider"`
	ProviderLabel         string                     `json:"provider_label"`
	Label                 string                     `json:"label"`
	Type                  ToolAccountType            `json:"type"`
	BillingTier           BillingTier                `json:"billing_tier"`
	DetectedBillingTier   BillingTier                `json:"detected_billing_tier"`
	BillingTierOverride   *BillingTier               `json:"billing_tier_override"`
	EffectiveBillingTier  BillingTier                `json:"effective_billing_tier"`
	AccessMode            AccessMode                 `json:"access_mode"`
	CredentialCustody     CredentialCustody          `json:"credential_custody"`
	CredentialState       CredentialState            `json:"credential_state"`
	BillingTierOverrideAt *string                    `json:"billing_tier_override_at"`
	PreferredTool         *string                    `json:"preferred_tool"`
	PromptCacheTTL        *PromptCacheChoice         `json:"prompt_cache_ttl"`
	UnusedCredit          *UnusedCredit              `json:"unused_credit"`
	AtZero                *AtZero                    `json:"at_zero"`
	CreditPerMonthUSD     *float64                   `json:"credit_per_month_usd"`
	CreditRenewsOn        *string                    `json:"credit_renews_on"`
	CreatedAt             string                     `json:"created_at"`
	Plan                  *string                    `json:"plan"`
	ManualOnly            bool                       `json:"manual_only"`
	Suspended             bool                       `json:"suspended"`
	AutoPick              bool                       `json:"auto_pick"`
	FillingKnown          bool                       `json:"filling_known"`
	ZDR                   string                     `json:"zdr"`
	Supervised            bool                       `json:"supervised"`
	StableIdentifier      bool                       `json:"stable_identifier"`
	LocalTo               *string                    `json:"local_to"`
	Main                  *string                    `json:"main"`
	QuotaReadable         QuotaReadable              `json:"quota_readable"`
	Machines              []ToolAccountMachineEntry  `json:"machines"`
	Attached              []OverviewAlias            `json:"attached"`
	Quotas                []OverviewQuota            `json:"quotas"`
	Declaration           map[string]json.RawMessage `json:"declaration"`
	AttachSuggestion      *OverviewAttachSuggestion  `json:"attach_suggestion,omitempty"`
}

// MachineWakeup describes the wakeup status of a session in GET /api/v3/machines.
type MachineWakeup struct {
	Mode   WakeMode `json:"mode"`
	Source string   `json:"source"`
	Yes    bool     `json:"yes"`
	Reason string   `json:"reason"`
}

// MachineSessionItem is one open session listed under a machine in GET /api/v3/machines.
type MachineSessionItem struct {
	SessionID         int64                      `json:"session_id"`
	Code              string                     `json:"code"`
	Handle            string                     `json:"handle"`
	AgentType         string                     `json:"agent_type"`
	WakeMode          WakeMode                   `json:"wake_mode"`
	Wakeup            MachineWakeup              `json:"wakeup"`
	Waiting           *string                    `json:"waiting"`
	VocabularyVersion int                        `json:"vocabulary_version"`
	Declaration       *CapabilityDeclaration     `json:"declaration"`
	Source            *string                    `json:"source"`
	Capabilities      map[string]json.RawMessage `json:"capabilities"`
	Metrics           SessionMetricsView         `json:"metrics"`
	Role              *string                    `json:"role"`
	Repo              string                     `json:"repo"`
	Adapter           string                     `json:"adapter"`
	ColorSlot         int                        `json:"color_slot"`
	ColorHex          *string                    `json:"color_hex"`
	Name              string                     `json:"name"`
	Machine           string                     `json:"machine"`
	State             SessionState               `json:"state"`
	Presence          *string                    `json:"presence"`
	PresenceNote      *string                    `json:"presence_note"`
	PresenceAt        *string                    `json:"presence_at"`
	StartedAt         string                     `json:"started_at"`
	LastSeenAt        string                     `json:"last_seen_at"`
	ToolAccountID     *int64                     `json:"tool_account_id"`
	Provider          *string                    `json:"provider"`
	AccountLabel      *string                    `json:"account_label"`
	Model             *string                    `json:"model"`
	Shell             *string                    `json:"shell"`
	Spaces            *[]string                  `json:"spaces,omitempty"`
	AllSpaces         *bool                      `json:"all_spaces,omitempty"`
}

func (s *MachineSessionItem) UnmarshalJSON(data []byte) error {
	type alias MachineSessionItem
	aux := struct {
		Metrics json.RawMessage `json:"metrics"`
		*alias
	}{alias: (*alias)(s)}
	if err := json.Unmarshal(data, &aux); err != nil {
		return err
	}
	metrics, err := unmarshalSessionMetricsView(aux.Metrics)
	if err != nil {
		return err
	}
	s.Metrics = metrics
	return nil
}

// InventoryTool is one detected tool in a machine's inventory.
type InventoryTool struct {
	Tool          string           `json:"tool"`
	State         ToolAccountState `json:"state"`
	Installed     bool             `json:"installed"`
	Version       *string          `json:"version"`
	SourceVersion *string          `json:"source_version"`
	Family        string           `json:"family"`
	Level         int              `json:"level"`
	Deprecated    bool             `json:"deprecated"`
}

// InventoryRoot is one detected workspace root in a machine's inventory.
type InventoryRoot struct {
	Path     string           `json:"path"`
	State    ToolAccountState `json:"state"`
	TrustNew bool             `json:"trust_new"`
}

// InventoryAccount is one detected tool account in a machine's inventory.
type InventoryAccount struct {
	Provider         string           `json:"provider"`
	Label            *string          `json:"label"`
	State            ToolAccountState `json:"state"`
	StableIdentifier *string          `json:"stable_identifier"`
}

// MachineInventory groups tools, roots, and tool accounts declared by a machine.
type MachineInventory struct {
	Tools        []InventoryTool    `json:"tools"`
	Roots        []InventoryRoot    `json:"roots"`
	ToolAccounts []InventoryAccount `json:"tool_accounts"`
}

// MachineConnector describes the connector daemon state on a machine.
type MachineConnector struct {
	Version     string          `json:"version"`
	Fingerprint string          `json:"fingerprint"`
	Contract    json.RawMessage `json:"contract"`
	DeclaredAt  *string         `json:"declared_at"`
	SeenAt      *string         `json:"seen_at"`
	Alive       bool            `json:"alive"`
}

// MachineInstallation describes one coding-tool installation on a machine in GET /api/v3/machines.
type MachineInstallation struct {
	ID                 int64                       `json:"id"`
	Tool               string                      `json:"tool"`
	Version            *string                     `json:"version"`
	State              ToolAccountState            `json:"state"`
	Installed          *bool                       `json:"installed,omitempty"`
	ToolAccountID      *int64                      `json:"tool_account_id"`
	CredentialMissing  bool                        `json:"credential_missing,omitempty"`
	Capabilities       map[string]CapabilityEntry  `json:"capabilities"`
	Declaration        map[string]json.RawMessage  `json:"declaration"`
	AgoraModel         *string                     `json:"agora_model"`
	ModelDescriptions  map[string]ModelDescription `json:"model_descriptions"`
	MeasuredAt         *string                     `json:"measured_at"`
	TestedMinVersion   *string                     `json:"tested_min_version"`
	TestedMaxVersion   *string                     `json:"tested_max_version"`
	CompatStatus       string                      `json:"compat_status"`
	VersionMajor       *string                     `json:"version_major,omitempty"`
	UntestedMajor      bool                        `json:"untested_major,omitempty"`
	MajorConfirmedBy   *string                     `json:"major_confirmed_by,omitempty"`
	MajorConfirmedAt   *string                     `json:"major_confirmed_at,omitempty"`
	InstalledMajors    []InstalledToolMajor        `json:"installed_majors,omitempty"`
	SelectedMajor      *string                     `json:"selected_major,omitempty"`
	SelectedMajorBy    *string                     `json:"selected_major_by,omitempty"`
	SelectedMajorAt    *string                     `json:"selected_major_at,omitempty"`
	Family             string                      `json:"family"`
	Level              int                         `json:"level"`
	Deprecated         bool                        `json:"deprecated"`
	MCP                *InstallationMCP            `json:"mcp,omitempty"`
	AvailableVersion   *string                     `json:"available_version,omitempty"`
	AvailableCheckedAt *string                     `json:"available_checked_at,omitempty"`
	AvailableCompat    CompatStatus                `json:"available_compat_status,omitempty"`
	Update             *ToolUpdateProgress         `json:"update,omitempty"`
	// LaunchConsent is absent when it does not apply or cannot be told.
	LaunchConsent *LaunchConsent `json:"launch_consent,omitempty"`
	// ConsentRequest follows the owner's consent while it is still awaited.
	ConsentRequest *LaunchConsentRequest `json:"consent_request,omitempty"`
	DecidedBy      *string               `json:"decided_by,omitempty"`
	DecidedAt      *string               `json:"decided_at,omitempty"`
}

// MachineRepository describes one repository entry on a machine in GET /api/v3/machines.
type MachineRepository struct {
	Key         string              `json:"key"`
	Path        string              `json:"path"`
	Name        string              `json:"name"`
	Tools       []string            `json:"tools"`
	State       ToolAccountState    `json:"state"`
	Checked     bool                `json:"checked"`
	LaunchState *ProjectLaunchState `json:"launch_state,omitempty"`
	UnderRoot   *string             `json:"under_root"`
	Declared    bool                `json:"declared"`
	Ignored     bool                `json:"ignored"`
	Missing     bool                `json:"missing"`
}

// MachineGlobalMCP describes one global MCP server known on a machine
// (detected in an auditable tool's global config, allowed in config.json,
// or decided in inventory_choices). Holds names only.
type MachineGlobalMCP struct {
	Name             string           `json:"name"`
	Tools            []string         `json:"tools"`
	State            ToolAccountState `json:"state"`
	Detected         bool             `json:"detected"`
	AllowedByFile    bool             `json:"allowed_by_file"`
	EffectiveAllowed bool             `json:"effective_allowed"`
	Missing          bool             `json:"missing"`
}

// MachineGlobalMCPPolicy summarizes a machine's global MCP auditing state.
type MachineGlobalMCPPolicy struct {
	ServerAudit bool `json:"server_audit"`
	FileAudit   bool `json:"file_audit"`
}

// MachineOverview describes one machine in GET /api/v3/machines.
type MachineOverview struct {
	ID                  int64                      `json:"id"`
	Machine             string                     `json:"machine"`
	Mine                bool                       `json:"mine"`
	Kind                MachineKind                `json:"kind"`
	System              json.RawMessage            `json:"system"`
	Connector           *MachineConnector          `json:"connector"`
	AccessCut           bool                       `json:"access_cut"`
	Capabilities        map[string]CapabilityEntry `json:"capabilities"`
	Roots               []string                   `json:"roots"`
	Inventory           *MachineInventory          `json:"inventory"`
	Installations       []MachineInstallation      `json:"installations"`
	Sessions            []MachineSessionItem       `json:"sessions"`
	Repositories        []MachineRepository        `json:"repositories"`
	LaunchState         *MachineLaunchState        `json:"launch_state,omitempty"`
	LaunchableProjects  *int                       `json:"launchable_projects,omitempty"`
	CountedProjects     *int                       `json:"counted_projects,omitempty"`
	NewProjectsState    *MachineLaunchState        `json:"new_projects_state,omitempty"`
	TrustedFolders      *int                       `json:"trusted_folders,omitempty"`
	CountedFolders      *int                       `json:"counted_folders,omitempty"`
	MissingRepositories int                        `json:"missing_repositories"`
	RepositoriesToCheck int                        `json:"repositories_to_check"`
	ToConfirm           int                        `json:"to_confirm"`
	ToolAccounts        []int64                    `json:"tool_accounts"`
	GlobalMCPs          []MachineGlobalMCP         `json:"global_mcps,omitempty"`
	GlobalMCPPolicy     *MachineGlobalMCPPolicy    `json:"global_mcp_policy,omitempty"`
	Owner               *string                    `json:"owner,omitempty"`
	LaunchesElsewhere   *bool                      `json:"launches_elsewhere,omitempty"`
	Unread              []UnreadPart               `json:"unread,omitempty"`
	// Scopes (unowned systemd scopes) and Linger (user systemd linger) are
	// served on the caller's own machines only.
	Scopes *MachineScopes `json:"scopes,omitempty"`
	Linger LingerState    `json:"linger,omitempty"`
	Load   *MachineLoad   `json:"load,omitempty"`

	PendingProjectCommands int `json:"pending_project_commands,omitempty"`
}

// MachinesOverviewResponse is returned by GET /api/v3/machines.
type MachinesOverviewResponse struct {
	VocabularyVersion int                   `json:"vocabulary_version"`
	Now               string                `json:"now"`
	Machines          []MachineOverview     `json:"machines"`
	ToolAccounts      []OverviewToolAccount `json:"tool_accounts"`
	Unread            []UnreadPart          `json:"unread,omitempty"`
}
