package apiv3

import (
	"encoding/json"
	"time"
)

// DriftKind is the kind of a collector-reported repository drift.
type DriftKind string

// Drift kinds.
const (
	DriftKindSystemdUnit  DriftKind = "systemd_unit"
	DriftKindTimer        DriftKind = "timer"
	DriftKindK3sNamespace DriftKind = "k3s_namespace"
	DriftKindPort         DriftKind = "port"
	DriftKindDomain       DriftKind = "domain"
	DriftKindOther        DriftKind = "other"
)

// AllDriftKinds returns every drift kind.
func AllDriftKinds() []DriftKind {
	return []DriftKind{
		DriftKindSystemdUnit,
		DriftKindTimer,
		DriftKindK3sNamespace,
		DriftKindPort,
		DriftKindDomain,
		DriftKindOther,
	}
}

// Valid reports whether k is one of the closed list.
func (k DriftKind) Valid() bool {
	switch k {
	case DriftKindSystemdUnit,
		DriftKindTimer,
		DriftKindK3sNamespace,
		DriftKindPort,
		DriftKindDomain,
		DriftKindOther:
		return true
	default:
		return false
	}
}

// PreflightIssueKind is the kind of a sheet pre-flight issue.
type PreflightIssueKind string

// Pre-flight issue kinds.
const (
	PreflightIssueKindAgentHandle     PreflightIssueKind = "agent_handle"
	PreflightIssueKindOtherRepository PreflightIssueKind = "other_repository"
	PreflightIssueKindRepositoryKey   PreflightIssueKind = "repository_key"
	PreflightIssueKindForgeHost       PreflightIssueKind = "forge_host"
	PreflightIssueKindMachineName     PreflightIssueKind = "machine_name"
	PreflightIssueKindIPAddress       PreflightIssueKind = "ip_address"
	PreflightIssueKindPort            PreflightIssueKind = "port"
	PreflightIssueKindPath            PreflightIssueKind = "path"
	PreflightIssueKindDomain          PreflightIssueKind = "domain"
)

// AllPreflightIssueKinds returns every pre-flight issue kind.
func AllPreflightIssueKinds() []PreflightIssueKind {
	return []PreflightIssueKind{
		PreflightIssueKindAgentHandle,
		PreflightIssueKindOtherRepository,
		PreflightIssueKindRepositoryKey,
		PreflightIssueKindForgeHost,
		PreflightIssueKindMachineName,
		PreflightIssueKindIPAddress,
		PreflightIssueKindPort,
		PreflightIssueKindPath,
		PreflightIssueKindDomain,
	}
}

// Valid reports whether k is one of the closed list.
func (k PreflightIssueKind) Valid() bool {
	switch k {
	case PreflightIssueKindAgentHandle,
		PreflightIssueKindOtherRepository,
		PreflightIssueKindRepositoryKey,
		PreflightIssueKindForgeHost,
		PreflightIssueKindMachineName,
		PreflightIssueKindIPAddress,
		PreflightIssueKindPort,
		PreflightIssueKindPath,
		PreflightIssueKindDomain:
		return true
	default:
		return false
	}
}

// MachineKind is the kind of a machine (machines.kind).
type MachineKind string

// Machine kinds.
const (
	MachineKindMachine     MachineKind = "machine"
	MachineKindApplication MachineKind = "application"
)

// AllMachineKinds returns every machine kind.
func AllMachineKinds() []MachineKind {
	return []MachineKind{MachineKindMachine, MachineKindApplication}
}

// Valid reports whether k is one of the closed list.
func (k MachineKind) Valid() bool {
	switch k {
	case MachineKindMachine, MachineKindApplication:
		return true
	default:
		return false
	}
}

// SheetAuthorKind is the author kind of a repository sheet version.
type SheetAuthorKind string

// Sheet author kinds.
const (
	SheetAuthorKindHuman  SheetAuthorKind = "human"
	SheetAuthorKindAgent  SheetAuthorKind = "agent"
	SheetAuthorKindImport SheetAuthorKind = "import"
)

// AllSheetAuthorKinds returns every sheet author kind.
func AllSheetAuthorKinds() []SheetAuthorKind {
	return []SheetAuthorKind{SheetAuthorKindHuman, SheetAuthorKindAgent, SheetAuthorKindImport}
}

// Valid reports whether k is one of the closed list.
func (k SheetAuthorKind) Valid() bool {
	switch k {
	case SheetAuthorKindHuman, SheetAuthorKindAgent, SheetAuthorKindImport:
		return true
	default:
		return false
	}
}

// RepoProposalStatus describes the outcome status of POST /api/v3/projects/propose.
type RepoProposalStatus string

// Repository proposal outcome statuses.
const (
	RepoProposalStatusPending          RepoProposalStatus = "pending"
	RepoProposalStatusAlreadyConfirmed RepoProposalStatus = "already_confirmed"
)

// AllRepoProposalStatuses returns every valid repository proposal status.
func AllRepoProposalStatuses() []RepoProposalStatus {
	return []RepoProposalStatus{RepoProposalStatusPending, RepoProposalStatusAlreadyConfirmed}
}

// Valid reports whether s is a defined repository proposal status.
func (s RepoProposalStatus) Valid() bool {
	switch s {
	case RepoProposalStatusPending, RepoProposalStatusAlreadyConfirmed:
		return true
	default:
		return false
	}
}

// RepoProposalState describes the persisted inventory state of a proposed repository.
type RepoProposalState string

// Repository proposal inventory states.
const (
	RepoProposalStateDetected  RepoProposalState = "detected"
	RepoProposalStateConfirmed RepoProposalState = "confirmed"
)

// AllRepoProposalStates returns every valid repository proposal state.
func AllRepoProposalStates() []RepoProposalState {
	return []RepoProposalState{RepoProposalStateDetected, RepoProposalStateConfirmed}
}

// Valid reports whether s is a defined repository proposal state.
func (s RepoProposalState) Valid() bool {
	switch s {
	case RepoProposalStateDetected, RepoProposalStateConfirmed:
		return true
	default:
		return false
	}
}

// ReferenceEntry is an internal cross-reference from one sheet to another project.
type ReferenceEntry struct {
	_                  struct{} `api:"name=ReferenceIn"`
	Topic              string   `json:"topic" api:"max=300,default="`
	TargetRepositoryID *int64   `json:"target_repository_id"`
	TargetDisplayName  string   `json:"target_display_name" api:"max=200,default="`
	Note               string   `json:"note" api:"max=300,default="`
}

// PreflightIssue describes one violation detected by the anti-leak pre-flight check.
type PreflightIssue struct {
	Field      string             `json:"field"`
	Kind       PreflightIssueKind `json:"kind"`
	Matched    string             `json:"matched"`
	Message    string             `json:"message"`
	Suggestion string             `json:"suggestion"`
}

// MeasuredPresence holds collector-measured host metadata for a repository.
type MeasuredPresence struct {
	SystemdUnits  []string `json:"systemd_units"`
	Timers        []string `json:"timers"`
	K3sNamespaces []string `json:"k3s_namespaces"`
	Ports         []string `json:"ports"`
	Domains       []string `json:"domains"`
}

// ProjectActivity summarizes computed activity for a repository.
type ProjectActivity struct {
	Score          int        `json:"score"`
	LiveSessions   int        `json:"live_sessions"`
	RecentSessions int        `json:"recent_sessions"`
	OpenThreads    int        `json:"open_threads"`
	RecentThreads  int        `json:"recent_threads"`
	LastActivityAt *time.Time `json:"last_activity_at"`
}

// RepoMachineSummary is a compact machine presence entry for who-handles results.
type RepoMachineSummary struct {
	Machine string `json:"machine"`
	Online  bool   `json:"online"`
}

// WhoHandlesResult is a single ranked match from RankWhoHandles.
type WhoHandlesResult struct {
	RepositoryID  int64                `json:"repository_id"`
	DisplayName   string               `json:"display_name"`
	Title         string               `json:"title"`
	Mission       string               `json:"mission"`
	MatchKind     string               `json:"match_kind"`
	Score         int                  `json:"score"`
	ActivityScore int                  `json:"activity_score"`
	Machines      []RepoMachineSummary `json:"machines"`
	ReferredBy    []string             `json:"referred_by"`
}

// WhoHandlesResponse is the complete result of GET /api/v3/projects/who-handles.
type WhoHandlesResponse struct {
	Topic                 string             `json:"topic"`
	Results               []WhoHandlesResult `json:"results"`
	Hint                  *string            `json:"hint"`
	ConfidentialityNotice string             `json:"confidentiality_notice,omitempty"`
}

// ProjectView is the wire DTO for a project view.
type ProjectView struct {
	ID                    int64               `json:"id"`
	CanonicalKey          string              `json:"canonical_key"`
	KeyAliases            []string            `json:"key_aliases"`
	Spaces                []string            `json:"spaces"`
	AllSpaces             bool                `json:"all_spaces"`
	ClientZDR             bool                `json:"client_zdr"`
	NoSupervised          bool                `json:"no_supervised"`
	DisplayName           string              `json:"display_name"`
	ColorKey              string              `json:"color_key"`
	ColorSlot             int                 `json:"color_slot"`
	ColorHex              *string             `json:"color_hex"`
	Status                ProjectStatus       `json:"status"`
	CurrentVersion        int                 `json:"current_version"`
	ModifiedAt            *string             `json:"modified_at"`
	VerifiedAt            *string             `json:"verified_at"`
	VerifiedBy            *string             `json:"verified_by"`
	Mark                  *string             `json:"mark"`
	MarkReason            *string             `json:"mark_reason"`
	MarkAt                *string             `json:"mark_at"`
	MarkBy                *string             `json:"mark_by"`
	MergedIntoID          *int64              `json:"merged_into_id"`
	CreatedAt             string              `json:"created_at"`
	UpdatedAt             string              `json:"updated_at"`
	Sheet                 *SheetVersion       `json:"sheet"`
	ActiveAgents          []ActiveAgent       `json:"active_agents"`
	Presences             []Presence          `json:"presences"`
	Drifts                []Drift             `json:"drifts"`
	Mandate               *Mandate            `json:"mandate"`
	Activity              ProjectActivity     `json:"activity"`
	ActivityScore         int                 `json:"activity_score"`
	Stale                 bool                `json:"stale"`
	ShowableOutside       bool                `json:"showable_outside"`
	Versions              []SheetVersion      `json:"versions,omitempty"`
	ConfidentialityNotice string              `json:"confidentiality_notice,omitempty"`
	MandateHistory        *[]MandateHistory   `json:"mandate_history,omitempty"`
	MergedRepositories    *[]MergedRepository `json:"merged_repositories,omitempty"`
}

// SheetVersion is the wire DTO for a repository sheet version.
type SheetVersion struct {
	ID               int64            `json:"id"`
	RepositoryID     int64            `json:"repository_id"`
	Version          int              `json:"version"`
	Title            string           `json:"title"`
	Mission          string           `json:"mission"`
	Purpose          string           `json:"purpose"`
	WhatToAsk        []string         `json:"what_to_ask"`
	Responsibilities string           `json:"responsibilities"`
	OutOfScope       []string         `json:"out_of_scope"`
	Status           ProjectStatus    `json:"status"`
	References       []ReferenceEntry `json:"references"`
	ProjectKey       *string          `json:"project_key"`
	LastingKnowledge string           `json:"lasting_knowledge"`
	AuthorKind       SheetAuthorKind  `json:"author_kind"`
	AuthorLabel      string           `json:"author_label"`
	Reason           string           `json:"reason"`
	PreflightOK      bool             `json:"preflight_ok"`
	PreflightIssues  []PreflightIssue `json:"preflight_issues"`
	RestoredFrom     *int             `json:"restored_from"`
	CreatedAt        string           `json:"created_at"`
	// Author attribution fields are added only by enrichment; raw JSON keeps
	// present-as-null semantics for unset authors.
	AuthorAgentID   *int64  `json:"author_agent_id,omitempty"`
	AuthorSessionID *int64  `json:"author_session_id,omitempty"`
	AuthorMachine   *string `json:"author_machine,omitempty"`
}

// ActiveAgent is the wire DTO for an active agent on a project.
type ActiveAgent struct {
	AgentID      int64  `json:"agent_id"`
	Name         string `json:"name"`
	Handle       string `json:"handle"`
	Machine      string `json:"machine"`
	AgentType    string `json:"agent_type"`
	SessionCount int    `json:"session_count"`
	LastSeenAt   string `json:"last_seen_at"`
}

// MandateHistory is the wire DTO for a repository mandate history entry.
type MandateHistory struct {
	ID         int64   `json:"id"`
	Scope      string  `json:"scope"`
	Exceptions string  `json:"exceptions"`
	Active     bool    `json:"active"`
	GrantedAt  string  `json:"granted_at"`
	GrantedBy  string  `json:"granted_by"`
	RevokedAt  *string `json:"revoked_at"`
	RevokedBy  *string `json:"revoked_by"`
}

// MergedRepository is the wire DTO for a merged source repository entry.
type MergedRepository struct {
	ID           int64  `json:"id"`
	MergeID      int64  `json:"merge_id"`
	DisplayName  string `json:"display_name"`
	CanonicalKey string `json:"canonical_key"`
	MergedAt     string `json:"merged_at"`
	MergedBy     string `json:"merged_by"`
}

// ForgeAlias is the wire DTO for a forge host alias.
type ForgeAlias struct {
	ID            int64  `json:"id"`
	AliasHost     string `json:"alias_host"`
	CanonicalHost string `json:"canonical_host"`
	CreatedAt     string `json:"created_at"`
	CreatedBy     string `json:"created_by"`
}

// ProjectMachine is the wire DTO for a project machine summary.
type ProjectMachine struct {
	ID     int64       `json:"id"`
	Name   string      `json:"name"`
	Kind   MachineKind `json:"kind"`
	Online bool        `json:"online"`
}

// ProjectListSummary is the wire DTO for project list summary counters.
type ProjectListSummary struct {
	Total        int `json:"total"`
	Active       int `json:"active"`
	Archived     int `json:"archived"`
	WithoutSheet int `json:"without_sheet"`
	ToReview     int `json:"to_review"`
	Disputed     int `json:"disputed"`
	Stale        int `json:"stale"`
}

// ProjectListResponse is the wire DTO for GET /api/v3/projects and /ui/projects.
type ProjectListResponse struct {
	Items                 []ProjectView       `json:"items"`
	Count                 int                 `json:"count"`
	Summary               *ProjectListSummary `json:"summary,omitempty"`
	ForgeAliases          *[]ForgeAlias       `json:"forge_aliases,omitempty"`
	Machines              *[]ProjectMachine   `json:"machines,omitempty"`
	ConfidentialityNotice string              `json:"confidentiality_notice,omitempty"`
}

// Presence is the wire DTO for a repository presence.
type Presence struct {
	ID            int64             `json:"id"`
	RepositoryID  int64             `json:"repository_id"`
	MachineID     int64             `json:"machine_id"`
	Machine       string            `json:"machine"`
	Path          string            `json:"path"`
	Role          string            `json:"role"`
	ArchivedAt    *string           `json:"archived_at"`
	UpdatedAt     string            `json:"updated_at"`
	UpdatedBy     string            `json:"updated_by"`
	Measured      *MeasuredPresence `json:"measured"`
	MachineOnline bool              `json:"machine_online"`
}

// Drift is the wire DTO for a repository drift.
type Drift struct {
	ID           int64           `json:"id"`
	RepositoryID int64           `json:"repository_id"`
	MachineID    int64           `json:"machine_id"`
	Machine      string          `json:"machine"`
	Fingerprint  string          `json:"fingerprint"`
	Kind         DriftKind       `json:"kind"`
	Subject      string          `json:"subject"`
	Summary      string          `json:"summary"`
	Details      json.RawMessage `json:"details"`
	DetectedAt   string          `json:"detected_at"`
	ResolvedAt   *string         `json:"resolved_at"`
	ResolvedBy   *string         `json:"resolved_by"`
	Resolution   *string         `json:"resolution"`
}

// Mandate is the wire DTO for a repository mandate.
type Mandate struct {
	ID         int64   `json:"id"`
	Scope      string  `json:"scope"`
	Exceptions string  `json:"exceptions"`
	GrantedAt  string  `json:"granted_at"`
	GrantedBy  string  `json:"granted_by"`
	RevokedAt  *string `json:"revoked_at"`
	RevokedBy  *string `json:"revoked_by"`
	Active     bool    `json:"active"`
}

// CheckSheetResponse is the wire DTO for POST /api/v3/projects/{repo_id}/sheet/check.
type CheckSheetResponse struct {
	OK     bool             `json:"ok"`
	Issues []PreflightIssue `json:"issues"`
}

// DeclareSameResponse is the wire DTO for POST /api/v3/projects/same.
type DeclareSameResponse struct {
	MergeID             int64       `json:"merge_id"`
	TargetRepository    ProjectView `json:"target_repository"`
	SourceRepository    ProjectView `json:"source_repository"`
	Kept                ProjectView `json:"kept"`
	AbsorbedID          int64       `json:"absorbed_id"`
	AbsorbedDisplayName string      `json:"absorbed_display_name"`
	TransferredAliases  []string    `json:"transferred_aliases"`
}

// UnmergeResponse is the wire DTO for POST /api/v3/projects/{repo_id}/unmerge.
type UnmergeResponse struct {
	MergeID          int64       `json:"merge_id"`
	Reverted         bool        `json:"reverted"`
	TargetRepository ProjectView `json:"target_repository"`
	SourceRepository ProjectView `json:"source_repository"`
	Restored         ProjectView `json:"restored"`
}

// ProposeRepositoryResponse is the wire DTO for POST /api/v3/projects/propose.
type ProposeRepositoryResponse struct {
	Status      RepoProposalStatus `json:"status"`
	MachineID   int64              `json:"machine_id"`
	Machine     string             `json:"machine"`
	Key         string             `json:"key"`
	Path        string             `json:"path"`
	Name        string             `json:"name"`
	State       RepoProposalState  `json:"state"`
	RequestedAt *string            `json:"requested_at"`
}
