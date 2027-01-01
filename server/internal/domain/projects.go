package domain

import (
	"encoding/json"
	"regexp"
	"time"

	"odea/shared/apiv3"
)

const (
	ProjectStaleDays             = 30
	ProjectActiveWindowDays      = 30
	ProjectConflictWindowHours   = 48
	ProjectDisputeEscalationDays = 7

	ProjectTitleMax        = 160
	ProjectMissionMax      = 400
	ProjectTextMax         = 8000
	ProjectItemMax         = 500
	ProjectItemsMax        = 40
	ProjectReasonMax       = 300
	ProjectKeyMax          = 40
	ProjectDisplayNameMax  = 200
	ProjectCanonicalKeyMax = 512
	ProjectPathMax         = 1024
	ProjectRoleMax         = 1000
	ProjectRefsMax         = 40

	ProjectLastingKnowledgeMax = 300

	MeasuredItemsMax    = 200
	MeasuredItemMax     = 255
	DriftBatchMax       = 200
	DriftSubjectMax     = 255
	DriftSummaryMax     = 500
	DriftFingerprintMax = 255

	ServiceNameMax       = 160
	ServiceDescMax       = 4000
	ServiceTargetMax     = 200
	ExposureEndpointsMax = 50
	ExposureEndpointMax  = 255
	ExposureNotesMax     = 1000

	MandateScopeMax      = 2000
	MandateExceptionsMax = 4000

	DirectoryConfidentialityNotice = "Internal project directory: you participate in a thread with an external participant. " +
		"You may consult the directory to orient yourself, but never disclose project names, " +
		"sheets, or the existence of other projects to external participants without the owner's " +
		"explicit approval."
)

type Repository struct {
	ID                 int64
	OwnerUserID        int64
	CanonicalKey       string
	DisplayName        string
	Status             string
	CurrentVersion     int
	VerifiedAt         *time.Time
	VerifiedBy         string
	Mark               string
	MarkReason         string
	MarkAt             *time.Time
	MarkBy             string
	ResponderAgentID   *int64
	ResponderConfirmed bool
	ResponderSuggested string
	MergedIntoID       *int64
	MergedAt           *time.Time
	MergedBy           string
	Spaces             []string
	AllSpaces          bool
	ClientZDR          bool
	NoSupervised       bool
	CreatedAt          time.Time
	UpdatedAt          time.Time
}

type ReferenceEntry = apiv3.ReferenceEntry

type ShowableSheet struct {
	Title            string        `json:"title"`
	Mission          string        `json:"mission"`
	Purpose          string        `json:"purpose"`
	WhatToAsk        []string      `json:"what_to_ask"`
	Responsibilities string        `json:"responsibilities"`
	OutOfScope       []string      `json:"out_of_scope"`
	Status           ProjectStatus `json:"status,omitempty"`
}

type PreflightIssue = apiv3.PreflightIssue

type RepositorySheetVersion struct {
	ID               int64
	RepositoryID     int64
	Version          int
	Title            string
	Mission          string
	Purpose          string
	WhatToAsk        []string
	Responsibilities string
	OutOfScope       []string
	LastingKnowledge string
	Status           string
	References       []ReferenceEntry
	ProjectKey       *string
	AuthorKind       string
	AuthorLabel      string
	AuthorAgentID    *int64
	AuthorSessionID  *int64
	AuthorMachine    string
	Reason           string
	PreflightOK      bool
	PreflightIssues  []PreflightIssue
	RestoredFrom     *int
	CreatedAt        time.Time
}

type MeasuredPresence = apiv3.MeasuredPresence

type RepositoryPresence struct {
	ID            int64
	RepositoryID  int64
	MachineID     int64
	MachineName   string
	Path          string
	Role          string
	ArchivedAt    *time.Time
	UpdatedAt     time.Time
	UpdatedBy     string
	Measured      MeasuredPresence
	MeasuredAt    *time.Time
	MeasuredBy    string
	MachineOnline bool
}

type SheetDiffValue struct {
	raw json.RawMessage
}

func NewSheetDiffValue(v any) SheetDiffValue {
	b, err := json.Marshal(v)
	if err != nil {
		return SheetDiffValue{raw: json.RawMessage("null")}
	}
	return SheetDiffValue{raw: b}
}

func (v SheetDiffValue) Raw() json.RawMessage { return v.raw }

func (v SheetDiffValue) MarshalJSON() ([]byte, error) {
	if len(v.raw) == 0 {
		return []byte("null"), nil
	}
	return v.raw, nil
}

func (v *SheetDiffValue) UnmarshalJSON(data []byte) error {
	if len(data) == 0 {
		v.raw = nil
		return nil
	}
	var parsed any
	if err := json.Unmarshal(data, &parsed); err != nil || parsed == nil {
		v.raw = nil
		return nil
	}
	b, err := json.Marshal(parsed)
	if err != nil {
		v.raw = nil
		return nil
	}
	v.raw = b
	return nil
}

type SheetDiffEntry struct {
	Field  string         `json:"field"`
	Before SheetDiffValue `json:"before"`
	After  SheetDiffValue `json:"after"`
}

type RepositoryAlert struct {
	ID           int64
	OwnerUserID  int64
	RepositoryID int64
	Kind         string
	BaseVersion  *int
	NewVersion   *int
	ActorLabel   string
	Reason       string
	Diff         []SheetDiffEntry
	DisputeAt    *time.Time
	CreatedAt    time.Time
	ResolvedAt   *time.Time
	ResolvedBy   string
	Resolution   string
}

type RepositoryMerge struct {
	ID                 int64
	OwnerUserID        int64
	SourceRepositoryID int64
	TargetRepositoryID int64
	TransferredAliases []string
	CopiedPresences    []int64
	MergedAt           time.Time
	MergedBy           string
	RevertedAt         *time.Time
	RevertedBy         string
}

type RepositoryDrift struct {
	ID           int64
	OwnerUserID  int64
	RepositoryID int64
	MachineID    int64
	MachineName  string
	Fingerprint  string
	Kind         string
	Subject      string
	Summary      string
	Details      map[string]json.RawMessage
	DetectedAt   time.Time
	CreatedAt    time.Time
	ResolvedAt   *time.Time
	ResolvedBy   string
	Resolution   string
}

type ThreadSheetVisibility struct {
	ID           int64
	ThreadID     int64
	RepositoryID int64
	OwnerUserID  int64
	State        string
	DecidedAt    time.Time
	DecidedBy    string
}

type ServiceExposure struct {
	Public       bool     `json:"public"`
	AuthRequired bool     `json:"auth_required"`
	BindScope    string   `json:"bind_scope"`
	Endpoints    []string `json:"endpoints"`
	Notes        string   `json:"notes"`
}

type ServiceExposureAudit struct {
	DangerousGap bool   `json:"dangerous_gap"`
	Severity     string `json:"severity"`
	Code         string `json:"code"`
	Summary      string `json:"summary"`
}

type PublishedService struct {
	ID                    int64
	OwnerUserID           int64
	RepositoryID          int64
	RepositoryDisplayName string
	PublicName            string
	Description           string
	AudienceKind          string
	AudienceTarget        string
	State                 string
	Exposure              *ServiceExposure
	ExposureMeasuredAt    *time.Time
	ExposureMeasuredBy    string
	ExposureAudit         *ServiceExposureAudit
	CreatedAt             time.Time
	CreatedBy             string
	UpdatedAt             time.Time
	PublishedAt           *time.Time
	PublishedBy           string
	WithdrawnAt           *time.Time
	WithdrawnBy           string
	// Repository linkage and exposure data are never carried by such a service.
	External bool
}

type RepositoryMandate struct {
	ID           int64
	OwnerUserID  int64
	RepositoryID int64
	Scope        string
	Exceptions   string
	GrantedAt    time.Time
	GrantedBy    string
	RevokedAt    *time.Time
	RevokedBy    string
}

type AgentActivityRow struct {
	AgentID          int64
	Name             string
	Machine          string
	AgentType        string
	Repo             string
	SessionCWDs      []string
	SessionCount     int
	OpenSessionCount int
	LastSeenAt       time.Time
}

func (r AgentActivityRow) Handle() string {
	if r.Machine != "" {
		return r.Name + "@" + r.Machine
	}
	return r.Name
}

type ProjectThreadActivity struct {
	ThreadID       int64
	State          string
	LastActivityAt time.Time
}

type ProjectActivity = apiv3.ProjectActivity

type RepoMachineSummary = apiv3.RepoMachineSummary

type RepoSearchEntry struct {
	RepositoryID     int64
	DisplayName      string
	Title            string
	Mission          string
	Purpose          string
	WhatToAsk        []string
	Responsibilities string
	OutOfScope       []string
	References       []ReferenceEntry
	Status           string
	ActivityScore    int
	Machines         []RepoMachineSummary
}

type WhoHandlesResult = apiv3.WhoHandlesResult

type WhoHandlesResponse = apiv3.WhoHandlesResponse

type PreflightOptions struct {
	OwnDisplayName    string
	OtherDisplayNames []string
	MachineNames      []string
	ForgeHosts        []string
	OtherKeys         []string
}

type DriftInput struct {
	RepositoryID *int64
	CanonicalKey string
	DisplayName  string
	Path         string
	Kind         string
	Subject      string
	Fingerprint  string
	Summary      string
	Details      map[string]json.RawMessage
	DetectedAt   string
}

type ForgeAlias struct {
	AliasHost     string
	CanonicalHost string
}

type ForgeAliasRow struct {
	ID            int64
	AliasHost     string
	CanonicalHost string
	CreatedAt     time.Time
	CreatedBy     string
}

var slugSepRe = regexp.MustCompile(`[\s_]+`)

var (
	agentHandleRe = regexp.MustCompile(`[a-z][a-z0-9._-]{1,62}@[a-z0-9][a-z0-9._-]{1,62}`)

	ipv4Re = regexp.MustCompile(`\d{1,3}(?:\.\d{1,3}){3}`)

	localhostRe = regexp.MustCompile(`(?i)\blocalhost\b`)
	wordPortRe  = regexp.MustCompile(`(?i)\b(ports?\s+\d{2,5}(?:\s*[-–]\s*\d{2,5})?)\b`)

	colonPortRe = regexp.MustCompile(`:([1-9]\d{1,4})\b`)

	tildePathRe   = regexp.MustCompile(`~/[^\s,;)'"]+`)
	absUnixPathRe = regexp.MustCompile(`/(?:home|etc|var|opt|mnt|srv|usr|tmp|root|Users)(?:/[^\s,;)'"]*)?`)
	winPathRe     = regexp.MustCompile(`[A-Za-z]:\\[^\s,;)'"]+`)
	urlRe         = regexp.MustCompile(`(?i)\bhttps?://[^\s)>,;'"]+`)
	domainRe      = regexp.MustCompile(`(?i)[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?(?:\.[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?)*\.(?:org|com|net|io|fr|dev|app|local|lan|internal|cloud|ai|co|eu|uk|de|ch|ca|gg|xyz|tech|info|me|biz)`)
)

var (
	searchTokenRe      = regexp.MustCompile(`[\p{L}\p{Nd}][\p{L}\p{Nd}\p{M}._-]*`)
	urbanisationHintRe = regexp.MustCompile(`(?i)(?:\bport\b|^\d{2,5}$|\.(?:service|timer|socket|org|com|net|lan|local)\b)`)
)
