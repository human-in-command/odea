package httpx

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// WriteAPINotFound writes the canonical 404 error envelope for unknown sub-routes.
func WriteAPINotFound(w http.ResponseWriter, r *http.Request, logger *slog.Logger) {
	WriteError(w, r, logger, domain.NotFound(
		apiv3.CodeNotFound,
		"The requested API route or resource was not found.",
		"Verify the endpoint path and resource identifier.",
	))
}

// ProjectViewJSON is the wire DTO for a project view.
type ProjectViewJSON struct {
	ID                    int64                   `json:"id"`
	CanonicalKey          string                  `json:"canonical_key"`
	KeyAliases            []string                `json:"key_aliases"`
	Spaces                []string                `json:"spaces"`
	AllSpaces             bool                    `json:"all_spaces"`
	ClientZDR             bool                    `json:"client_zdr"`
	NoSupervised          bool                    `json:"no_supervised"`
	DisplayName           string                  `json:"display_name"`
	Status                domain.ProjectStatus    `json:"status"`
	CurrentVersion        int                     `json:"current_version"`
	ModifiedAt            *string                 `json:"modified_at"`
	VerifiedAt            *string                 `json:"verified_at"`
	VerifiedBy            *string                 `json:"verified_by"`
	Mark                  *string                 `json:"mark"`
	MarkReason            *string                 `json:"mark_reason"`
	MarkAt                *string                 `json:"mark_at"`
	MarkBy                *string                 `json:"mark_by"`
	MergedIntoID          *int64                  `json:"merged_into_id"`
	CreatedAt             string                  `json:"created_at"`
	UpdatedAt             string                  `json:"updated_at"`
	Sheet                 *SheetVersionJSON       `json:"sheet"`
	ActiveAgents          []ActiveAgentJSON       `json:"active_agents"`
	Presences             []PresenceJSON          `json:"presences"`
	Drifts                []DriftJSON             `json:"drifts"`
	Mandate               *MandateJSON            `json:"mandate"`
	Activity              domain.ProjectActivity  `json:"activity"`
	ActivityScore         int                     `json:"activity_score"`
	Stale                 bool                    `json:"stale"`
	ShowableOutside       bool                    `json:"showable_outside"`
	Versions              []SheetVersionJSON      `json:"versions,omitempty"`
	ConfidentialityNotice string                  `json:"confidentiality_notice,omitempty"`
	MandateHistory        *[]MandateHistoryJSON   `json:"mandate_history,omitempty"`
	MergedRepositories    *[]MergedRepositoryJSON `json:"merged_repositories,omitempty"`
}

// SheetVersionJSON is the wire DTO for a repository sheet version.
type SheetVersionJSON struct {
	ID               int64                   `json:"id"`
	RepositoryID     int64                   `json:"repository_id"`
	Version          int                     `json:"version"`
	Title            string                  `json:"title"`
	Mission          string                  `json:"mission"`
	Purpose          string                  `json:"purpose"`
	WhatToAsk        []string                `json:"what_to_ask"`
	Responsibilities string                  `json:"responsibilities"`
	OutOfScope       []string                `json:"out_of_scope"`
	Status           domain.ProjectStatus    `json:"status"`
	References       []domain.ReferenceEntry `json:"references"`
	ProjectKey       *string                 `json:"project_key"`
	AuthorKind       domain.SheetAuthorKind  `json:"author_kind"`
	AuthorLabel      string                  `json:"author_label"`
	Reason           string                  `json:"reason"`
	PreflightOK      bool                    `json:"preflight_ok"`
	PreflightIssues  []domain.PreflightIssue `json:"preflight_issues"`
	RestoredFrom     *int                    `json:"restored_from"`
	CreatedAt        string                  `json:"created_at"`
	// Author attribution fields are added only by enrichment; raw JSON keeps
	// present-as-null semantics for unset authors.
	AuthorAgentID   *int64  `json:"author_agent_id,omitempty"`
	AuthorSessionID *int64  `json:"author_session_id,omitempty"`
	AuthorMachine   *string `json:"author_machine,omitempty"`
}

// ActiveAgentJSON is the wire DTO for an active agent on a project.
type ActiveAgentJSON struct {
	AgentID      int64  `json:"agent_id"`
	Name         string `json:"name"`
	Handle       string `json:"handle"`
	Machine      string `json:"machine"`
	AgentType    string `json:"agent_type"`
	SessionCount int    `json:"session_count"`
	LastSeenAt   string `json:"last_seen_at"`
}

// MandateHistoryJSON is the wire DTO for a repository mandate history entry.
type MandateHistoryJSON struct {
	ID         int64   `json:"id"`
	Scope      string  `json:"scope"`
	Exceptions string  `json:"exceptions"`
	Active     bool    `json:"active"`
	GrantedAt  string  `json:"granted_at"`
	GrantedBy  string  `json:"granted_by"`
	RevokedAt  *string `json:"revoked_at"`
	RevokedBy  *string `json:"revoked_by"`
}

// MergedRepositoryJSON is the wire DTO for a merged source repository entry.
type MergedRepositoryJSON struct {
	ID           int64  `json:"id"`
	MergeID      int64  `json:"merge_id"`
	DisplayName  string `json:"display_name"`
	CanonicalKey string `json:"canonical_key"`
	MergedAt     string `json:"merged_at"`
	MergedBy     string `json:"merged_by"`
}

// ForgeAliasJSON is the wire DTO for a forge host alias.
type ForgeAliasJSON struct {
	ID            int64  `json:"id"`
	AliasHost     string `json:"alias_host"`
	CanonicalHost string `json:"canonical_host"`
	CreatedAt     string `json:"created_at"`
	CreatedBy     string `json:"created_by"`
}

// ForgeAliasesPayload is the wire DTO for the forge aliases list response.
type ForgeAliasesPayload struct {
	Items []ForgeAliasJSON `json:"items"`
}

// MachineJSON is the wire DTO for a project machine summary.
type MachineJSON struct {
	ID     int64              `json:"id"`
	Name   string             `json:"name"`
	Kind   domain.MachineKind `json:"kind"`
	Online bool               `json:"online"`
}

// SheetDiffValueJSON wraps domain.SheetDiffValue in httpx so webcontract
// can read its TypeScript union without crossing package ASTs.
type SheetDiffValueJSON struct {
	raw json.RawMessage
}

// WebContractType declares the TypeScript union MarshalJSON writes.
func (SheetDiffValueJSON) WebContractType() string {
	return "string | string[] | { topic: string; target_display_name: string; note: string }[] | null"
}

// MarshalJSON encodes the stored JSON value, or null when unset.
func (v SheetDiffValueJSON) MarshalJSON() ([]byte, error) {
	if len(v.raw) == 0 {
		return []byte("null"), nil
	}
	return v.raw, nil
}

// SheetDiffEntryJSON is the wire DTO for a sheet diff entry.
type SheetDiffEntryJSON struct {
	Field  string             `json:"field"`
	Before SheetDiffValueJSON `json:"before"`
	After  SheetDiffValueJSON `json:"after"`
}

// SheetDiffEntriesJSON converts domain sheet diff entries to wire DTOs.
func SheetDiffEntriesJSON(diffs []domain.SheetDiffEntry) []SheetDiffEntryJSON {
	out := make([]SheetDiffEntryJSON, 0, len(diffs))
	for _, d := range diffs {
		out = append(out, SheetDiffEntryJSON{
			Field:  d.Field,
			Before: SheetDiffValueJSON{raw: d.Before.Raw()},
			After:  SheetDiffValueJSON{raw: d.After.Raw()},
		})
	}
	return out
}

// ForYouProjectAlertJSON is the wire DTO for a For You project alert.
type ForYouProjectAlertJSON struct {
	ID             int64                      `json:"id"`
	RepositoryID   int64                      `json:"repository_id"`
	RepositoryKey  string                     `json:"repository_key"`
	RepositoryName string                     `json:"repository_name"`
	DisplayName    string                     `json:"display_name"`
	Spaces         *[]string                  `json:"spaces,omitempty"`
	AllSpaces      *bool                      `json:"all_spaces,omitempty"`
	Kind           domain.RepositoryAlertKind `json:"kind"`
	BaseVersion    *int                       `json:"base_version"`
	NewVersion     *int                       `json:"new_version"`
	BaseAuthor     *string                    `json:"base_author,omitempty"`
	NewAuthor      *string                    `json:"new_author,omitempty"`
	ActorLabel     string                     `json:"actor_label"`
	Reason         string                     `json:"reason"`
	Diff           []SheetDiffEntryJSON       `json:"diff"`
	DisputeAt      *time.Time                 `json:"dispute_at,omitempty"`
	CreatedAt      string                     `json:"created_at"`
}

// ProjectListSummaryJSON is the wire DTO for project list summary counters.
type ProjectListSummaryJSON struct {
	Total        int `json:"total"`
	Active       int `json:"active"`
	Archived     int `json:"archived"`
	WithoutSheet int `json:"without_sheet"`
	ToReview     int `json:"to_review"`
	Disputed     int `json:"disputed"`
	Stale        int `json:"stale"`
}

// ProjectListPayload is the wire DTO for GET /api/v3/projects and /ui/projects.
type ProjectListPayload struct {
	Items                 []ProjectViewJSON       `json:"items"`
	Count                 int                     `json:"count"`
	Summary               *ProjectListSummaryJSON `json:"summary,omitempty"`
	ForgeAliases          *[]ForgeAliasJSON       `json:"forge_aliases,omitempty"`
	Machines              *[]MachineJSON          `json:"machines,omitempty"`
	ConfidentialityNotice string                  `json:"confidentiality_notice,omitempty"`
}

// ProjectSummaryJSON is the wire DTO for a single project summary item.
type ProjectSummaryJSON struct {
	ID              int64                `json:"id"`
	CanonicalKey    string               `json:"canonical_key"`
	KeyAliases      []string             `json:"key_aliases"`
	DisplayName     string               `json:"display_name"`
	Title           string               `json:"title"`
	Mission         string               `json:"mission"`
	Status          domain.ProjectStatus `json:"status"`
	ProjectKey      *string              `json:"project_key"`
	CurrentVersion  int                  `json:"current_version"`
	ModifiedAt      *string              `json:"modified_at"`
	VerifiedAt      *string              `json:"verified_at"`
	Stale           bool                 `json:"stale"`
	Mark            *string              `json:"mark"`
	OpenDriftsCount int                  `json:"open_drifts_count"`
	Spaces          []string             `json:"spaces"`
	AllSpaces       bool                 `json:"all_spaces"`
	Presences       []PresenceJSON       `json:"presences"`
}

// ProjectsSummaryPayload is the wire DTO for GET /api/v3/projects/summary.
type ProjectsSummaryPayload struct {
	Items []ProjectSummaryJSON `json:"items"`
	Count int                  `json:"count"`
}

// PresenceJSON is the wire DTO for a repository presence.
type PresenceJSON struct {
	ID            int64                    `json:"id"`
	RepositoryID  int64                    `json:"repository_id"`
	MachineID     int64                    `json:"machine_id"`
	Machine       string                   `json:"machine"`
	Path          string                   `json:"path"`
	Role          string                   `json:"role"`
	ArchivedAt    *string                  `json:"archived_at"`
	UpdatedAt     string                   `json:"updated_at"`
	UpdatedBy     string                   `json:"updated_by"`
	Measured      *domain.MeasuredPresence `json:"measured"`
	MachineOnline bool                     `json:"machine_online"`
}

// DriftJSON is the wire DTO for a repository drift.
type DriftJSON struct {
	ID           int64            `json:"id"`
	RepositoryID int64            `json:"repository_id"`
	MachineID    int64            `json:"machine_id"`
	Machine      string           `json:"machine"`
	Fingerprint  string           `json:"fingerprint"`
	Kind         domain.DriftKind `json:"kind"`
	Subject      string           `json:"subject"`
	Summary      string           `json:"summary"`
	Details      json.RawMessage  `json:"details"`
	DetectedAt   string           `json:"detected_at"`
	ResolvedAt   *string          `json:"resolved_at"`
	ResolvedBy   *string          `json:"resolved_by"`
	Resolution   *string          `json:"resolution"`
}

// MandateJSON is the wire DTO for a repository mandate.
type MandateJSON struct {
	ID         int64   `json:"id"`
	Scope      string  `json:"scope"`
	Exceptions string  `json:"exceptions"`
	GrantedAt  string  `json:"granted_at"`
	GrantedBy  string  `json:"granted_by"`
	RevokedAt  *string `json:"revoked_at"`
	RevokedBy  *string `json:"revoked_by"`
	Active     bool    `json:"active"`
}

// PushDriftsItem is a sealed union member of PushDriftsPayload.Items.
type PushDriftsItem interface {
	isPushDriftsItem()
}

// DriftPushItemJSON is a recorded/deduplicated drift item in PushDriftsPayload.
type DriftPushItemJSON struct {
	DriftJSON
	DisplayName string `json:"display_name"`
	DriftID     int64  `json:"drift_id"`
	Status      string `json:"status"`
}

func (DriftPushItemJSON) isPushDriftsItem() {}

// DriftPushNoDriftJSON is an ignored/no-drift item in PushDriftsPayload.
type DriftPushNoDriftJSON struct {
	RepositoryID *int64 `json:"repository_id"`
	DriftID      *int64 `json:"drift_id"`
	Fingerprint  string `json:"fingerprint"`
	Status       string `json:"status"`
}

func (DriftPushNoDriftJSON) isPushDriftsItem() {}

// PushDriftsPayload is the wire DTO for POST /api/v3/projects/drifts.
type PushDriftsPayload struct {
	Machine      string           `json:"machine"`
	Created      int              `json:"created"`
	Deduplicated int              `json:"deduplicated"`
	Ignored      int              `json:"ignored"`
	Recorded     int              `json:"recorded"`
	Items        []PushDriftsItem `json:"items"`
}

// ServiceItemJSON is a sealed union member of ServicesPayload.Items.
type ServiceItemJSON interface {
	isServiceItemJSON()
}

// ExternalServiceJSON is the wire DTO for an external published service.
type ExternalServiceJSON struct {
	ID             int64   `json:"id"`
	PublicName     string  `json:"public_name"`
	Description    string  `json:"description"`
	AudienceKind   string  `json:"audience_kind"`
	AudienceTarget string  `json:"audience_target"`
	State          string  `json:"state"`
	PublishedAt    *string `json:"published_at"`
	Own            bool    `json:"own"`
}

func (ExternalServiceJSON) isServiceItemJSON() {}

// OwnServiceJSON is the wire DTO for an owner's published service.
type OwnServiceJSON struct {
	ID                    int64                        `json:"id"`
	RepositoryID          int64                        `json:"repository_id"`
	RepositoryDisplayName string                       `json:"repository_display_name"`
	PublicName            string                       `json:"public_name"`
	Description           string                       `json:"description"`
	AudienceKind          string                       `json:"audience_kind"`
	AudienceTarget        string                       `json:"audience_target"`
	State                 string                       `json:"state"`
	Exposure              *domain.ServiceExposure      `json:"exposure"`
	ExposureMeasuredAt    *string                      `json:"exposure_measured_at"`
	ExposureMeasuredBy    *string                      `json:"exposure_measured_by"`
	ExposureAudit         *domain.ServiceExposureAudit `json:"exposure_audit"`
	CreatedAt             string                       `json:"created_at"`
	CreatedBy             string                       `json:"created_by"`
	UpdatedAt             string                       `json:"updated_at"`
	PublishedAt           *string                      `json:"published_at"`
	PublishedBy           *string                      `json:"published_by"`
	WithdrawnAt           *string                      `json:"withdrawn_at"`
	WithdrawnBy           *string                      `json:"withdrawn_by"`
	Own                   bool                         `json:"own"`
}

func (OwnServiceJSON) isServiceItemJSON() {}

// ServicesPayload is the wire DTO for GET /api/v3/services and /ui/services.
type ServicesPayload struct {
	Items []ServiceItemJSON `json:"items"`
	Count int               `json:"count"`
}

// AlertJSON is the wire DTO for a repository review alert.
type AlertJSON struct {
	ID           int64                      `json:"id"`
	RepositoryID int64                      `json:"repository_id"`
	Kind         domain.RepositoryAlertKind `json:"kind"`
	BaseVersion  *int                       `json:"base_version"`
	NewVersion   *int                       `json:"new_version"`
	ActorLabel   string                     `json:"actor_label"`
	Reason       string                     `json:"reason"`
	Diff         []SheetDiffEntryJSON       `json:"diff"`
	CreatedAt    string                     `json:"created_at"`
	ResolvedAt   *string                    `json:"resolved_at"`
	ResolvedBy   *string                    `json:"resolved_by"`
	Resolution   *string                    `json:"resolution"`
}

// CheckSheetPayload is the wire DTO for POST /api/v3/projects/{repo_id}/sheet/check.
type CheckSheetPayload struct {
	OK     bool                    `json:"ok"`
	Issues []domain.PreflightIssue `json:"issues"`
}

// DeclareSamePayload is the wire DTO for POST /api/v3/projects/same.
type DeclareSamePayload struct {
	MergeID             int64           `json:"merge_id"`
	TargetRepository    ProjectViewJSON `json:"target_repository"`
	SourceRepository    ProjectViewJSON `json:"source_repository"`
	Kept                ProjectViewJSON `json:"kept"`
	AbsorbedID          int64           `json:"absorbed_id"`
	AbsorbedDisplayName string          `json:"absorbed_display_name"`
	TransferredAliases  []string        `json:"transferred_aliases"`
}

// UnmergePayload is the wire DTO for POST /api/v3/projects/{repo_id}/unmerge.
type UnmergePayload struct {
	MergeID          int64           `json:"merge_id"`
	Reverted         bool            `json:"reverted"`
	TargetRepository ProjectViewJSON `json:"target_repository"`
	SourceRepository ProjectViewJSON `json:"source_repository"`
	Restored         ProjectViewJSON `json:"restored"`
}

// ListVersionsPayload is the wire DTO for GET /api/v3/projects/{repo_id}/versions.
type ListVersionsPayload struct {
	RepositoryID int64              `json:"repository_id"`
	Versions     []SheetVersionJSON `json:"versions"`
	Items        []SheetVersionJSON `json:"items"`
	Count        int                `json:"count"`
}

// ThreadSheetsPayload is the wire DTO for GET /api/v3/threads/{thread_id}/sheets.
type ThreadSheetsPayload struct {
	ThreadID int64                  `json:"thread_id"`
	Items    []domain.ShowableSheet `json:"items"`
	Sheets   []domain.ShowableSheet `json:"sheets"`
	Count    int                    `json:"count"`
}

// ThreadSheetItemJSON is the wire DTO for an item in UiThreadSheetsPayload.
type ThreadSheetItemJSON struct {
	RepositoryID       int64                   `json:"repository_id"`
	DisplayName        string                  `json:"display_name"`
	State              domain.ThreadSheetState `json:"state"`
	CanManage          bool                    `json:"can_manage"`
	ShowableOutside    bool                    `json:"showable_outside"`
	NeedsHumanApproval bool                    `json:"needs_human_approval"`
	DecidedAt          *string                 `json:"decided_at"`
	DecidedBy          *string                 `json:"decided_by"`
	Sheet              domain.ShowableSheet    `json:"sheet"`
}

// UiThreadSheetsPayload is the wire DTO for GET /api/v3/ui/threads/{thread_id}/sheets.
type UiThreadSheetsPayload struct {
	ThreadID             int64                 `json:"thread_id"`
	Items                []ThreadSheetItemJSON `json:"items"`
	Sheets               []ThreadSheetItemJSON `json:"sheets"`
	Count                int                   `json:"count"`
	SharedWithThirdParty *bool                 `json:"shared_with_third_party,omitempty"`
}

// ThreadSheetVisibilityPayload is the wire DTO for POST /api/v3/ui/threads/{thread_id}/sheets/{repo_id}.
type ThreadSheetVisibilityPayload struct {
	ThreadID     int64                   `json:"thread_id"`
	RepositoryID int64                   `json:"repository_id"`
	State        domain.ThreadSheetState `json:"state"`
	DecidedAt    string                  `json:"decided_at"`
	DecidedBy    string                  `json:"decided_by"`
}

// SpaceJSON is the wire DTO for a space.
type SpaceJSON struct {
	Key          string `json:"key"`
	Label        string `json:"label"`
	IsDefault    bool   `json:"is_default"`
	ProjectCount int    `json:"project_count"`
}

// SpacesListJSON is the wire DTO for GET /api/v3/ui/spaces.
type SpacesListJSON struct {
	Items []SpaceJSON `json:"items"`
}

// SpaceDeletedJSON is the wire DTO for DELETE /api/v3/ui/spaces/{key}.
type SpaceDeletedJSON struct {
	Deleted string `json:"deleted"`
}
