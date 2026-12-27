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

// ProjectViewJSON aliases apiv3.ProjectView.
type ProjectViewJSON = apiv3.ProjectView

// SheetVersionJSON aliases apiv3.SheetVersion.
type SheetVersionJSON = apiv3.SheetVersion

// ActiveAgentJSON aliases apiv3.ActiveAgent.
type ActiveAgentJSON = apiv3.ActiveAgent

// MandateHistoryJSON aliases apiv3.MandateHistory.
type MandateHistoryJSON = apiv3.MandateHistory

// MergedRepositoryJSON aliases apiv3.MergedRepository.
type MergedRepositoryJSON = apiv3.MergedRepository

// ForgeAliasJSON aliases apiv3.ForgeAlias.
type ForgeAliasJSON = apiv3.ForgeAlias

// ForgeAliasesPayload is the wire DTO for the forge aliases list response.
type ForgeAliasesPayload struct {
	Items []ForgeAliasJSON `json:"items"`
}

// MachineJSON aliases apiv3.ProjectMachine.
type MachineJSON = apiv3.ProjectMachine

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
	ForYouItemContext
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

// ProjectListSummaryJSON aliases apiv3.ProjectListSummary.
type ProjectListSummaryJSON = apiv3.ProjectListSummary

// ProjectListPayload aliases apiv3.ProjectListResponse.
type ProjectListPayload = apiv3.ProjectListResponse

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

// PresenceJSON aliases apiv3.Presence.
type PresenceJSON = apiv3.Presence

// DriftJSON aliases apiv3.Drift.
type DriftJSON = apiv3.Drift

// MandateJSON aliases apiv3.Mandate.
type MandateJSON = apiv3.Mandate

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

// CheckSheetPayload aliases apiv3.CheckSheetResponse.
type CheckSheetPayload = apiv3.CheckSheetResponse

// DeclareSamePayload aliases apiv3.DeclareSameResponse.
type DeclareSamePayload = apiv3.DeclareSameResponse

// UnmergePayload aliases apiv3.UnmergeResponse.
type UnmergePayload = apiv3.UnmergeResponse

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
	// Unread names the parts that could not be read.
	Unread []apiv3.UnreadPart `json:"unread,omitempty"`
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
	Unread             []apiv3.UnreadPart      `json:"unread,omitempty"`
}

// UiThreadSheetsPayload is the wire DTO for GET /api/v3/ui/threads/{thread_id}/sheets.
type UiThreadSheetsPayload struct {
	ThreadID             int64                 `json:"thread_id"`
	Items                []ThreadSheetItemJSON `json:"items"`
	Sheets               []ThreadSheetItemJSON `json:"sheets"`
	Count                int                   `json:"count"`
	SharedWithThirdParty *bool                 `json:"shared_with_third_party,omitempty"`
	Unread               []apiv3.UnreadPart    `json:"unread,omitempty"`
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
