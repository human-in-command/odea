package apiv3

import (
	"fmt"
	"time"
)

// SessionStartOutcome is the outcome of a POST /api/v3/sessions declaration.
type SessionStartOutcome string

// Session start outcomes.
const (
	SessionOutcomeAttached SessionStartOutcome = "attached"
	SessionOutcomeCreated  SessionStartOutcome = "created"
	SessionOutcomeResumed  SessionStartOutcome = "resumed"
)

// AllSessionStartOutcomes returns every session start outcome.
func AllSessionStartOutcomes() []SessionStartOutcome {
	return []SessionStartOutcome{SessionOutcomeAttached, SessionOutcomeCreated, SessionOutcomeResumed}
}

// Valid reports whether o is one of the closed list.
func (o SessionStartOutcome) Valid() bool {
	switch o {
	case SessionOutcomeAttached, SessionOutcomeCreated, SessionOutcomeResumed:
		return true
	default:
		return false
	}
}

// RoleHolderSummary identifies the open session currently holding a role.
type RoleHolderSummary struct {
	Code      string `json:"code"`
	Role      string `json:"role"`
	SessionID int64  `json:"session_id"`
}

// SessionIgnoredField records a field that was accepted with a warning/override
// during POST /api/v3/sessions (for example, an already-taken role).
type SessionIgnoredField struct {
	Field     string             `json:"field"`
	Announced string             `json:"announced,omitempty"`
	Applied   string             `json:"applied,omitempty"`
	HeldBy    *RoleHolderSummary `json:"held_by,omitempty"`
	Why       string             `json:"why"`
}

// DeclareSessionIdentity holds the declared identity summary in POST /api/v3/sessions.
type DeclareSessionIdentity struct {
	Handle    string `json:"handle"`
	Name      string `json:"name"`
	Machine   string `json:"machine"`
	AgentType string `json:"agent_type"`
	Repo      string `json:"repo"`
}

// DeclareSessionResponse is returned by POST /api/v3/sessions.
type DeclareSessionResponse struct {
	SessionID      int64                  `json:"session_id"`
	Code           string                 `json:"code"`
	Outcome        SessionStartOutcome    `json:"outcome"`
	Adapter        string                 `json:"adapter"`
	WakeMode       WakeMode               `json:"wake_mode"`
	Role           string                 `json:"role"`
	RelaunchState  RelaunchState          `json:"relaunch_state"`
	RelaunchOf     *int64                 `json:"relaunch_of"`
	RelaunchOfCode *string                `json:"relaunch_of_code"`
	RepositoryID   *int64                 `json:"repository_id"`
	Identity       DeclareSessionIdentity `json:"identity"`
	Ignored        *[]SessionIgnoredField `json:"ignored,omitempty"`
	// SessionSecretOutcome says what became of the secret sent with the declaration.
	SessionSecretOutcome SessionSecretOutcome `json:"session_secret_outcome"`
}

// WelcomeAccess is how the caller can access the welcome sheet.
type WelcomeAccess string

// Welcome access modes.
const (
	WelcomeAccessAPI     WelcomeAccess = "api"
	WelcomeAccessCommand WelcomeAccess = "command"
)

// AllWelcomeAccesses returns every welcome access mode.
func AllWelcomeAccesses() []WelcomeAccess {
	return []WelcomeAccess{WelcomeAccessAPI, WelcomeAccessCommand}
}

// Valid reports whether a is one of the closed list.
func (a WelcomeAccess) Valid() bool {
	switch a {
	case WelcomeAccessAPI, WelcomeAccessCommand:
		return true
	default:
		return false
	}
}

// WelcomeBirthKind describes how a session originated in the welcome sheet.
type WelcomeBirthKind string

// Welcome birth kinds.
const (
	WelcomeBirthLaunched  WelcomeBirthKind = "launched"
	WelcomeBirthManual    WelcomeBirthKind = "manual"
	WelcomeBirthResumed   WelcomeBirthKind = "resumed"
	WelcomeBirthSuccessor WelcomeBirthKind = "successor"
)

// AllWelcomeBirthKinds returns every welcome birth kind.
func AllWelcomeBirthKinds() []WelcomeBirthKind {
	return []WelcomeBirthKind{
		WelcomeBirthLaunched, WelcomeBirthManual, WelcomeBirthResumed, WelcomeBirthSuccessor,
	}
}

// Valid reports whether k is one of the closed list.
func (k WelcomeBirthKind) Valid() bool {
	switch k {
	case WelcomeBirthLaunched, WelcomeBirthManual, WelcomeBirthResumed, WelcomeBirthSuccessor:
		return true
	default:
		return false
	}
}

// CapabilityStaleKind is the kind of an outdated instruction file reported by the connector.
type CapabilityStaleKind string

// Stale item kinds.
const (
	CapabilityStaleSkill CapabilityStaleKind = "skill"
	CapabilityStaleGuide CapabilityStaleKind = "guide"
)

// AllCapabilityStaleKinds returns every stale item kind.
func AllCapabilityStaleKinds() []CapabilityStaleKind {
	return []CapabilityStaleKind{CapabilityStaleSkill, CapabilityStaleGuide}
}

// Valid reports whether k is one of the closed list.
func (k CapabilityStaleKind) Valid() bool {
	switch k {
	case CapabilityStaleSkill, CapabilityStaleGuide:
		return true
	default:
		return false
	}
}

// LaunchModelSource is how a launched session's model was chosen.
type LaunchModelSource string

// Launch model sources.
const (
	LaunchModelSourceOdea        LaunchModelSource = "odea"
	LaunchModelSourceArbitration LaunchModelSource = "arbitration"
	LaunchModelSourceRequested   LaunchModelSource = "requested"
	LaunchModelSourceTool        LaunchModelSource = "tool"
)

// AllLaunchModelSources returns every launch model source.
func AllLaunchModelSources() []LaunchModelSource {
	return []LaunchModelSource{
		LaunchModelSourceOdea, LaunchModelSourceArbitration, LaunchModelSourceRequested, LaunchModelSourceTool,
	}
}

// Valid reports whether s is one of the closed list.
func (s LaunchModelSource) Valid() bool {
	switch s {
	case LaunchModelSourceOdea, LaunchModelSourceArbitration, LaunchModelSourceRequested, LaunchModelSourceTool:
		return true
	default:
		return false
	}
}

// ThreadMandateMode is the mode of a thread's mandate.
type ThreadMandateMode string

// Thread mandate modes.
const (
	ThreadMandateModeFixed    ThreadMandateMode = "fixed"
	ThreadMandateModeFloating ThreadMandateMode = "floating"
)

// AllThreadMandateModes returns every thread mandate mode.
func AllThreadMandateModes() []ThreadMandateMode {
	return []ThreadMandateMode{ThreadMandateModeFixed, ThreadMandateModeFloating}
}

// Valid reports whether m is one of the closed list.
func (m ThreadMandateMode) Valid() bool {
	switch m {
	case ThreadMandateModeFixed, ThreadMandateModeFloating:
		return true
	default:
		return false
	}
}

// WelcomeRequestState is the delivery state of a request on a welcome sheet.
type WelcomeRequestState string

// Welcome request states.
const (
	WelcomeRequestStatePending             WelcomeRequestState = "pending"
	WelcomeRequestStateReceived            WelcomeRequestState = "received"
	WelcomeRequestStateInProgress          WelcomeRequestState = "in_progress"
	WelcomeRequestStateDone                WelcomeRequestState = "done"
	WelcomeRequestStateClosedWithoutAnswer WelcomeRequestState = "closed_without_answer"
)

// AllWelcomeRequestStates returns every welcome request state.
func AllWelcomeRequestStates() []WelcomeRequestState {
	return []WelcomeRequestState{
		WelcomeRequestStatePending,
		WelcomeRequestStateReceived,
		WelcomeRequestStateInProgress,
		WelcomeRequestStateDone,
		WelcomeRequestStateClosedWithoutAnswer,
	}
}

// Valid reports whether s is one of the closed list.
func (s WelcomeRequestState) Valid() bool {
	switch s {
	case WelcomeRequestStatePending, WelcomeRequestStateReceived, WelcomeRequestStateInProgress, WelcomeRequestStateDone, WelcomeRequestStateClosedWithoutAnswer:
		return true
	default:
		return false
	}
}

// WelcomeRepoQuestionKind is the kind of a welcome repository question.
type WelcomeRepoQuestionKind string

// Welcome repository question kinds.
const (
	WelcomeRepoQuestionKindMissingSheet WelcomeRepoQuestionKind = "missing_sheet"
	WelcomeRepoQuestionKindMachineDrift WelcomeRepoQuestionKind = "machine_drift"
	WelcomeRepoQuestionKindToReview     WelcomeRepoQuestionKind = "to_review"
	WelcomeRepoQuestionKindDisputed     WelcomeRepoQuestionKind = "disputed"
	WelcomeRepoQuestionKindStale        WelcomeRepoQuestionKind = "stale"
)

// AllWelcomeRepoQuestionKinds returns every welcome repository question kind.
func AllWelcomeRepoQuestionKinds() []WelcomeRepoQuestionKind {
	return []WelcomeRepoQuestionKind{
		WelcomeRepoQuestionKindMissingSheet, WelcomeRepoQuestionKindMachineDrift,
		WelcomeRepoQuestionKindToReview, WelcomeRepoQuestionKindDisputed,
		WelcomeRepoQuestionKindStale,
	}
}

// Valid reports whether k is one of the closed list.
func (k WelcomeRepoQuestionKind) Valid() bool {
	switch k {
	case WelcomeRepoQuestionKindMissingSheet, WelcomeRepoQuestionKindMachineDrift,
		WelcomeRepoQuestionKindToReview, WelcomeRepoQuestionKindDisputed,
		WelcomeRepoQuestionKindStale:
		return true
	default:
		return false
	}
}

// ProjectStatus is the lifecycle status of a project (repositories.status).
type ProjectStatus string

// Project statuses.
const (
	ProjectStatusActive   ProjectStatus = "active"
	ProjectStatusArchived ProjectStatus = "archived"
)

// AllProjectStatuses returns every project status.
func AllProjectStatuses() []ProjectStatus {
	return []ProjectStatus{ProjectStatusActive, ProjectStatusArchived}
}

// Valid reports whether s is one of the closed list.
func (s ProjectStatus) Valid() bool {
	switch s {
	case ProjectStatusActive, ProjectStatusArchived:
		return true
	default:
		return false
	}
}

// LevelFallback states that a launch did not get the level it asked for.
// Obtained is "" when the model that will run has no level.
type LevelFallback struct {
	Requested string `json:"requested"`
	Obtained  string `json:"obtained"`
	Reason    string `json:"reason"`
}

// Line says the fallback in one sentence; "" for none.
func (f *LevelFallback) Line() string {
	if f == nil || f.Requested == "" {
		return ""
	}
	obtained := f.Obtained
	if obtained == "" {
		obtained = "an unranked model"
	}
	return fmt.Sprintf("Level %s requested, %s obtained: %s.", f.Requested, obtained, f.Reason)
}

// WelcomeIdentity holds the identity section of the welcome payload.
type WelcomeIdentity struct {
	Handle      string  `json:"handle"`
	Name        string  `json:"name"`
	Machine     string  `json:"machine"`
	AgentType   string  `json:"agent_type"`
	Repo        string  `json:"repo"`
	SessionID   int64   `json:"session_id"`
	SessionCode string  `json:"session_code"`
	SessionRole *string `json:"session_role"`
}

// WelcomeSessionInfo holds the session metadata section of the welcome payload.
type WelcomeSessionInfo struct {
	ID             int64          `json:"id"`
	Code           string         `json:"code"`
	Role           *string        `json:"role"`
	WakeMode       WakeMode       `json:"wake_mode"`
	EffectiveMode  WakeMode       `json:"effective_mode"`
	Adapter        string         `json:"adapter"`
	OS             *string        `json:"os"`
	Shell          *string        `json:"shell"`
	StartedAt      time.Time      `json:"started_at"`
	RelaunchOf     *int64         `json:"relaunch_of"`
	RelaunchOfCode *string        `json:"relaunch_of_code"`
	RelaunchState  RelaunchState  `json:"relaunch_state"`
	Presence       *PresenceState `json:"presence"`
	PresenceNote   *string        `json:"presence_note"`
	PresenceAt     *time.Time     `json:"presence_at"`
}

// WelcomeBirthThread identifies the origin thread of a spawned session.
type WelcomeBirthThread struct {
	ID          int64  `json:"id"`
	Subject     string `json:"subject"`
	Participant bool   `json:"participant"`
}

// WelcomeBirth describes how a session originated: launched, successor, resumed, or manual.
type WelcomeBirth struct {
	Kind           WelcomeBirthKind    `json:"kind"` // "launched" | "successor" | "resumed" | "manual"
	Action         *int64              `json:"action,omitempty"`
	Signer         string              `json:"signer,omitempty"`
	Thread         *WelcomeBirthThread `json:"thread,omitempty"`
	BriefMessageID *int64              `json:"brief_message_id,omitempty"`
	Model          *string             `json:"model,omitempty"`
	ModelSource    *LaunchModelSource  `json:"model_source,omitempty"`
	LevelFallback  *LevelFallback      `json:"level_fallback,omitempty"`
	Previous       *string             `json:"previous,omitempty"`
	FirstThread    *int64              `json:"first_thread,omitempty"`
	RelaunchOf     *int64              `json:"relaunch_of,omitempty"`
	Name           *string             `json:"name,omitempty"`
}

// WelcomeInvitation describes a pending invitation accepted when this session declared.
type WelcomeInvitation struct {
	ThreadID  int64     `json:"thread_id"`
	Subject   string    `json:"subject"`
	Since     time.Time `json:"since"`
	InvitedBy string    `json:"invited_by"`
}

// WelcomeMandate describes the mandate holder on a fresh thread.
type WelcomeMandate struct {
	Holder string            `json:"holder"`
	Mode   ThreadMandateMode `json:"mode"`
}

// WelcomeFreshThread describes a fresh open thread in the orientation view.
type WelcomeFreshThread struct {
	ID             int64           `json:"id"`
	Subject        string          `json:"subject"`
	Type           string          `json:"type"`
	LastActivityAt time.Time       `json:"last_activity_at"`
	Unreceived     int             `json:"unreceived"`
	Goal           *string         `json:"goal"`
	GoalStale      bool            `json:"goal_stale"`
	GoalDate       *string         `json:"goal_date"`
	Mandate        *WelcomeMandate `json:"mandate"`
}

// WelcomeCompactThread describes a non-fresh open thread or unread thread entry.
type WelcomeCompactThread struct {
	ID         int64  `json:"id"`
	Subject    string `json:"subject"`
	Unreceived int    `json:"unreceived"`
}

// WelcomeThreads holds the orientation view of open threads and unread counts.
type WelcomeThreads struct {
	Items          []WelcomeFreshThread   `json:"items"`
	Total          int                    `json:"total"`
	Others         []WelcomeCompactThread `json:"others"`
	OthersTotal    int                    `json:"others_total"`
	Hidden         int                    `json:"hidden"`
	More           bool                   `json:"more"`
	Unread         []WelcomeCompactThread `json:"unread"`
	UnreadMessages int                    `json:"unread_messages"`
	UnreadThreads  int                    `json:"unread_threads"`
}

// WelcomeRequestThread identifies the thread of a pending request.
type WelcomeRequestThread struct {
	ID      int64  `json:"id"`
	Subject string `json:"subject"`
}

// WelcomeRequestItem describes a pending request addressed to the session.
type WelcomeRequestItem struct {
	ID           int64                `json:"id"`
	Thread       WelcomeRequestThread `json:"thread"`
	From         string               `json:"from"`
	External     bool                 `json:"external,omitempty"`
	CreatedAt    time.Time            `json:"created_at"`
	Ago          string               `json:"ago"`
	State        WelcomeRequestState  `json:"state"` // "pending" | "received" | "in_progress" | "done" | "closed_without_answer"
	ETAMinutes   *int                 `json:"eta_minutes"`
	ReceivedAt   *time.Time           `json:"received_at"`
	ReceivedMode *WakeMode            `json:"received_mode"`
}

// WelcomeRequests holds the requests waiting on the session.
type WelcomeRequests struct {
	Items []WelcomeRequestItem `json:"items"`
	Total int                  `json:"total"`
	More  bool                 `json:"more"`
}

// WelcomeBreadcrumbItem describes an unreceived breadcrumb entry.
type WelcomeBreadcrumbItem struct {
	ID        int64          `json:"id"`
	Kind      BreadcrumbKind `json:"kind"`
	ThreadID  *int64         `json:"thread_id"`
	Line      string         `json:"line"`
	CreatedAt time.Time      `json:"created_at"`
}

// WelcomeBreadcrumbs holds the unreceived breadcrumbs section.
type WelcomeBreadcrumbs struct {
	Items []WelcomeBreadcrumbItem `json:"items"`
	Total int                     `json:"total"`
	More  bool                    `json:"more"`
}

// WelcomeStaleItem describes an outdated skill or guide file reported by the connector.
type WelcomeStaleItem struct {
	Kind       CapabilityStaleKind `json:"kind"` // "skill" | "guide"
	Path       string              `json:"path"`
	Repository string              `json:"repository,omitempty"`
	Lines      []int               `json:"lines"`
	Reasons    []string            `json:"reasons"`
}

// WelcomeGapItem describes a single tool instruction discrepancy.
type WelcomeGapItem struct {
	Instruction string `json:"instruction"`
	Reading     string `json:"reading"`
	When        string `json:"when"` // "always" | "launched"
}

// WelcomeGaps holds the tool discrepancies section.
type WelcomeGaps struct {
	Tool  string           `json:"tool"`
	Items []WelcomeGapItem `json:"items"`
}

// WelcomeRepoQuestion holds an actionable repository sheet question.
type WelcomeRepoQuestion struct {
	Kind WelcomeRepoQuestionKind `json:"kind"`
	Text string                  `json:"text"`
}

// WelcomeRepository holds the compact "Your repository" summary for startup.
type WelcomeRepository struct {
	RepositoryID   int64                `json:"repository_id"`
	DisplayName    string               `json:"display_name"`
	Title          string               `json:"title"`
	Mission        string               `json:"mission"`
	Status         ProjectStatus        `json:"status"`
	CurrentVersion int                  `json:"current_version"`
	ModifiedAt     *time.Time           `json:"modified_at"`
	ModifiedDate   *string              `json:"modified_date"`
	VerifiedAt     *time.Time           `json:"verified_at"`
	VerifiedDate   *string              `json:"verified_date"`
	Mark           *string              `json:"mark"`
	MarkReason     *string              `json:"mark_reason"`
	MarkAt         *time.Time           `json:"mark_at"`
	MarkBy         *string              `json:"mark_by"`
	Stale          bool                 `json:"stale"`
	Question       *WelcomeRepoQuestion `json:"question"`

	LastingKnowledge string `json:"lasting_knowledge,omitempty"`
}

// WelcomeWaiting holds the summary counts of pending work.
type WelcomeWaiting struct {
	Requests       int `json:"requests"`
	Inbox          int `json:"inbox"`
	UnreadMessages int `json:"unread_messages"`
	UnreadThreads  int `json:"unread_threads"`
}

// WelcomeAskHuman holds the designated human for the "Ask <human>" example.
type WelcomeAskHuman struct {
	Handle *string `json:"handle"`
	Name   *string `json:"name"`
}

// SessionWelcomeResponse is returned by GET /api/v3/sessions/{session_id}/welcome
// and GET /api/v3/connector/sessions/{session_id}/welcome.
type SessionWelcomeResponse struct {
	SessionID             int64               `json:"session_id"`
	Code                  string              `json:"code"`
	Handle                string              `json:"handle"`
	Machine               string              `json:"machine"`
	Repo                  string              `json:"repo"`
	Role                  string              `json:"role"`
	Text                  string              `json:"text"`
	Welcome               string              `json:"welcome"`
	Lang                  string              `json:"lang"`
	Identity              WelcomeIdentity     `json:"identity"`
	Session               WelcomeSessionInfo  `json:"session"`
	Birth                 WelcomeBirth        `json:"birth"`
	Invitations           []WelcomeInvitation `json:"invitations"`
	Threads               WelcomeThreads      `json:"threads"`
	Requests              WelcomeRequests     `json:"requests"`
	Breadcrumbs           WelcomeBreadcrumbs  `json:"breadcrumbs"`
	Stale                 []WelcomeStaleItem  `json:"stale"`
	Gaps                  WelcomeGaps         `json:"gaps"`
	Repository            *WelcomeRepository  `json:"repository"`
	SharedExternalThreads []int64             `json:"shared_external_threads"`
	ClientZDRThreads      []int64             `json:"client_zdr_threads"`
	Rules                 []string            `json:"rules"`
	BaseRules             []string            `json:"base_rules"`
	Commands              string              `json:"commands"`
	Short                 bool                `json:"short"`
	Access                WelcomeAccess       `json:"access"`
	BaseURL               string              `json:"base_url"`
	InboxPending          int                 `json:"inbox_pending"`
	Waiting               WelcomeWaiting      `json:"waiting"`
	QuestionHuman         WelcomeAskHuman     `json:"question_human"`
	News                  []string            `json:"news"`
}

// RepositoryEndCheckResponse is returned by POST /api/v3/sessions/{session_id}/repository-end-check.
type RepositoryEndCheckResponse struct {
	Ask            bool    `json:"ask"`
	Reason         string  `json:"reason,omitempty"`
	Question       *string `json:"question"`
	RepositoryID   int64   `json:"repository_id,omitempty"`
	DisplayName    string  `json:"display_name,omitempty"`
	CurrentVersion *int    `json:"current_version,omitempty"`
	Describe       string  `json:"describe,omitempty"`
	Edit           string  `json:"edit,omitempty"`
	Verify         string  `json:"verify,omitempty"`
}
