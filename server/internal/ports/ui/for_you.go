package ui

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// UIForYouDisconnectionRow holds a disconnected tool row for /api/v3/ui/for-you.
type UIForYouDisconnectionRow struct {
	MachineID     int64
	Machine       string
	Tool          string
	Since         *time.Time
	Reason        string
	Reconnectable bool
}

// UIForYouAgentInviteRow holds a pending agent team invitation row for /api/v3/ui/for-you.
type UIForYouAgentInviteRow struct {
	ID                int64
	ThreadID          int64
	ThreadSubject     string
	TeamID            int64
	TeamName          string
	TargetAgentID     int64
	TargetAgentName   string
	TargetMachineName string
	TargetSessionID   *int64
	RequesterHandle   string
	Reason            string
	CreatedAt         time.Time
}

// UIForYouGatewayProposalRow holds a pending guest gateway proposal row for /api/v3/ui/for-you.
type UIForYouGatewayProposalRow struct {
	ID              int64
	ThreadID        int64
	ThreadSubject   string
	Name            string
	DurationH       int
	IncludeHistory  bool
	Permissions     string
	RequesterHandle string
	CreatedAt       time.Time
	Action          string
	TargetGatewayID *int64
	ReadUpTo        *int64
}

// UIForYouHandoffMetaRow holds requester and session metadata for an unseen handoff card.
type UIForYouHandoffMetaRow struct {
	Requester   string
	PrevName    string
	SuccID      *int64
	SuccCode    string
	SuccName    string
	DoneAt      *time.Time
	AbandonedAt *time.Time
}

// UIForYouJoinRequestRow holds an unresolved entry request row for /api/v3/ui/for-you.
type UIForYouJoinRequestRow struct {
	ID          int64
	ThreadID    int64
	Subject     string
	TeamID      *int64
	AgentID     int64
	AgentName   string
	AgentType   string
	MachineName string
	OwnerUserID *int64
	OwnerName   string
	SessionCode *string
	SessionRole *string
	Repo        *string
	Reason      string
	CreatedAt   time.Time

	ThreadScope        string
	ThreadOwnerUserID  int64
	TeamVisibility     string
	ViewerIsTeamMember bool
}

// UIForYouLoginRow holds an unseen new-IP login row for /api/v3/ui/for-you.
type UIForYouLoginRow struct {
	ID      int64
	At      time.Time
	OK      bool
	IP      string
	Origin  string
	Browser string
	NewIP   bool
	Method  string
}

// UIForYouFactorChangeRow holds an unseen auth factor change alert row for /api/v3/ui/for-you.
type UIForYouFactorChangeRow struct {
	ID      int64
	At      time.Time
	Action  domain.AuthFactorAction
	Kind    domain.AuthFactorKind
	Label   string
	IP      string
	Origin  string
	Browser string
}

// UIForYouPermissionRow holds an open permission request row with session metadata for /api/v3/ui/for-you.
type UIForYouPermissionRow struct {
	ID             int64
	RequestID      string
	SessionID      int64
	Kind           string
	Tool           string
	InputRaw       []byte
	InputTruncated bool
	InputSHA256    string
	OptionsRaw     []byte
	State          string
	Since          *time.Time
	ExpiresOn      *time.Time
	CreatedAt      time.Time
	SessionCode    string
	SessionRole    *string
	Handle         string
	AgentType      string
	Repo           string
	Machine        string
}

// UIForYouSessionMeasure holds shared session metrics columns for For You cards.
type UIForYouSessionMeasure struct {
	MachineID   int64
	AgentType   string
	Model       *string
	LastSeenAt  time.Time
	ContextUsed *int
	ContextMax  *int
	Nature      *string
	MetricState *string
	Reason      *string
	MeasuredAt  *time.Time
	MeasuredFor *time.Time
}

// UIForYouCompactionRow holds an open compaction action row for /api/v3/ui/for-you.
type UIForYouCompactionRow struct {
	ActionID        int64
	SessionID       int64
	ActionType      string
	ActionState     domain.ActionState
	SessionCode     string
	RequesterHandle string
	ParametersRaw   []byte
	Handle          string
	SessionRole     *string
	RequestedAt     time.Time
	Measure         UIForYouSessionMeasure
}

// UIForYouContextSessionRow holds an active session with measured context usage for /api/v3/ui/for-you.
type UIForYouContextSessionRow struct {
	SessionID   int64
	SessionCode string
	Handle      string
	Repo        string
	SessionRole *string
	ContextUsed int
	Measure     UIForYouSessionMeasure
}

// UIForYouNextWakeupRow holds the next active wakeup of a thread.
type UIForYouNextWakeupRow struct {
	At        time.Time
	Body      string
	Recurring bool
}

// UIForYouLastVisibleRow holds the last visible message and author identity of a thread.
type UIForYouLastVisibleRow struct {
	ThreadID    int64
	MessageID   int64
	Kind        domain.MessageKind
	Author      *string
	AgentID     int64
	AgentName   string
	AgentType   string
	OwnerUserID int64
}

// UIForYouExcerptRow holds a recent non-system message excerpt of a thread.
type UIForYouExcerptRow struct {
	ThreadID int64
	// MessageID is the message of the excerpt; AutoRequestID is the card of an
	// automatic answer that left (0 for any other message).
	MessageID     int64
	AutoRequestID int64
	// ReplyTo is the replied message, 0 for none; ReplyFile the file of it that
	// this message answers, as the signed-in person sees it.
	ReplyTo     int64
	ReplyFile   *domain.ReplyFile
	AgentID     int64
	OwnerUserID int64
	Author      string
	AgentName   string
	AgentType   string
	Repo        string
	Excerpt     string
	SessionCode *string
	SessionRole *string
	CreatedAt   time.Time
}

// UIForYouOpenThreadRow holds an open thread row visible to the operator.
type UIForYouOpenThreadRow struct {
	ID            int64
	Subject       string
	State         domain.ThreadState
	LastActivity  time.Time
	Goal          string
	LastMessageID int64
	PinKind       *string
	PinNote       *string
	PinnedAt      *time.Time
	Scope         string
	MeParticipant bool
}

// UIForYouSimpleSections holds the five bounded per-user non-thread sections
// of /api/v3/ui/for-you loaded in a single query.
type UIForYouSimpleSections struct {
	Disconnections  []UIForYouDisconnectionRow
	PendingInvites  []UIForYouAgentInviteRow
	GatewayProposal []UIForYouGatewayProposalRow
	NewLogins       []UIForYouLoginRow
	FactorChanges   []UIForYouFactorChangeRow
}

type UIForYouSectionsData struct {
	UIForYouSimpleSections
	JoinRequests    []UIForYouJoinRequestRow
	OpenPermissions []UIForYouPermissionRow
	Extras          *UIForYouSectionExtras
}

type UIForYouSectionExtras struct {
	WaitCards    []PermissionWaitCard
	WaitCardsErr error
	Consent      UIForYouConsentData
	ConsentErr   error
	RepoColors   []UIRepoColorSlot
}

type UIForYouConsentData struct {
	Installations []ConsentInstallationRow
	Actions       []ConsentActionRow
	Choices       []LaunchInventoryChoice
}

type UIForYouSessionCardsData struct {
	Compactions        []UIForYouCompactionRow
	ContextSessions    []UIForYouContextSessionRow
	DeclaredModels     []UIOverviewDeclaredModelsRow
	DeclaredModelsRead bool
}

type UIForYouOpenThreadCardsData struct {
	Threads     []UIForYouOpenThreadRow
	NextWakeups map[int64]UIForYouNextWakeupRow
	LastVisible []UIForYouLastVisibleRow
	Excerpts    []UIForYouExcerptRow
}

// UIForYouSectionsRepository reads non-thread section rows for /api/v3/ui/for-you.
type UIForYouSectionsRepository interface {
	ListForYouSections(ctx context.Context, userID int64, joinSince, now time.Time) (UIForYouSectionsData, error)
	ListForYouItemThreads(ctx context.Context, userID int64, actionIDs, sessionIDs []int64) (actionThreads, sessionThreads map[int64]int64, threadSubjects map[int64]string, err error)
}

// UIForYouThreadsRepository reads thread, compaction, and context-session rows for /api/v3/ui/for-you.
type UIForYouThreadsRepository interface {
	ListForYouSessionCards(ctx context.Context, userID int64) (UIForYouSessionCardsData, error)
	ListForYouOpenThreadCards(ctx context.Context, userID int64) (UIForYouOpenThreadCardsData, error)
}
