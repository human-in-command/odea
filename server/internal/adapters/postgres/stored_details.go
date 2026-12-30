package postgres

// The JSON objects the repositories write themselves: audit_log.details and the
// result of an action. Fields are declared in the alphabetical order of their
// keys, the order in which they have always been written.

type nameDetails struct {
	Name string `json:"name"`
}

type renameDetails struct {
	After  string `json:"after"`
	Before string `json:"before"`
}

type invitationCreateDetails struct {
	Email          *string `json:"email"`
	ExpiresAt      string  `json:"expires_at"`
	Label          *string `json:"label"`
	OrganizationID int64   `json:"organization_id"`
	Role           string  `json:"role"`
	TeamID         *int64  `json:"team_id"`
}

type organizationDetails struct {
	OrganizationID int64 `json:"organization_id"`
}

type teamDetails struct {
	Name           string `json:"name"`
	OrganizationID int64  `json:"organization_id"`
}

type loginDetails struct {
	Login string `json:"login"`
}

type teamMemberRemoveDetails struct {
	Login          string  `json:"login"`
	OrganizationID int64   `json:"organization_id"`
	Threads        []int64 `json:"threads"`
}

type organizationMemberDetails struct {
	Login   string  `json:"login"`
	Role    string  `json:"role"`
	Threads []int64 `json:"threads"`
}

type organizationRoleDetails struct {
	Login        string `json:"login"`
	PreviousRole string `json:"previous_role"`
	Role         string `json:"role"`
}

type userOrganizationDetails struct {
	Login          string `json:"login"`
	OrganizationID int64  `json:"organization_id"`
}

type userCreateDetails struct {
	Login          string `json:"login"`
	OrganizationID int64  `json:"organization_id"`
	Via            string `json:"via"`
}

type organizationJoinDetails struct {
	Login  string `json:"login"`
	Role   string `json:"role"`
	TeamID *int64 `json:"team_id"`
}

type teamMemberAddDetails struct {
	Login          string `json:"login"`
	OrganizationID int64  `json:"organization_id"`
}

type invitationAcceptDetails struct {
	OrganizationID int64  `json:"organization_id"`
	Role           string `json:"role"`
}

type availabilityMemberDetails struct {
	AgentID int64 `json:"agent_id"`
	TeamID  int64 `json:"team_id"`
}

type availabilityGrantDetails struct {
	Agent     string  `json:"agent"`
	Direction string  `json:"direction"`
	ExpiresAt *string `json:"expires_at"`
	Liaison   string  `json:"liaison"`
	Team      string  `json:"team"`
}

type availabilityUpdateDetails struct {
	Direction string  `json:"direction"`
	ExpiresAt *string `json:"expires_at"`
	Liaison   string  `json:"liaison,omitempty"`
}

type availabilityExpireDetails struct {
	AgentID   int64  `json:"agent_id"`
	ExpiresAt string `json:"expires_at"`
	TeamID    int64  `json:"team_id"`
}

type launchesElsewhereDetails struct {
	LaunchesElsewhere bool `json:"launches_elsewhere"`
}

type billingOverrideDetails struct {
	DetectedTier  string  `json:"detected_tier"`
	EffectiveTier string  `json:"effective_tier"`
	Label         string  `json:"label"`
	Override      *string `json:"override"`
	Previous      *string `json:"previous"`
	Provider      string  `json:"provider"`
}

type compactionResult struct {
	ContextAfter  int    `json:"context_after"`
	ContextBefore int    `json:"context_before"`
	Observed      string `json:"observed"`
}

type silentLaunchPatch struct {
	SilentReported   bool   `json:"silent_reported"`
	SilentReportedAt string `json:"silent_reported_at"`
}

// nameTakenDetails is the "existing" detail of the name_taken_on_machine refusal.
type nameTakenDetails struct {
	AgentType string `json:"agent_type"`
	Repo      string `json:"repo"`
	Since     string `json:"since"`
}
