package ui

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type UIOrganizationMembership struct {
	ID    int64
	Name  string
	Role  string
	State string
}

type UIUserProfile struct {
	User                          domain.User
	Display                       string
	AutoSuccessor                 bool
	AutoSuccessorThreshold        *int
	AutoSwitchOnUnavailable       bool
	WakeupsPaused                 bool
	WarmHibernateEnabled          bool
	WarmHibernateIdleMinutes      int
	WarmHibernateContextMin       int
	WarmHibernateFallbackRequests *int
	WarmHibernateFallbackTokens   *int64
	Organizations                 []UIOrganizationMembership
}

type UIPendingRequest struct {
	MessageID              int64
	ThreadID               int64
	ThreadSubject          string
	AuthorHandle           string
	AuthorAgentType        string
	AuthorExternal         bool
	AuthorPublicNameSource string
	AuthorOwnerName        string
	AuthorRef              string
	AuthorSessionCode      *string
	AuthorSessionRole      *string
	AuthorRepo             *string
	Content                string
	Summary                string
	Options                []byte
	Recommended            *int
	CreatedAt              time.Time
	ReceivedAt             *time.Time
	StartedAt              *time.Time
	ETAMinutes             *int
	RemindAt               *time.Time
	Confidences            []int
	Stakes                 string
	// After a merge this is the surviving project; empty unless the person owns it.
	ProjectName string
	ColorSlot   *int
	ColorHex    string
	AnswerMode  domain.QuestionAnswerMode
	AnswerState *domain.QuestionAnswerState
	Urgency     domain.QuestionUrgency
	ExpiresAt   *time.Time
	ExpiredAt   *time.Time
}

type UIProjectAlert struct {
	ID             int64
	RepositoryID   int64
	RepositoryKey  string
	RepositoryName string
	Spaces         []string
	AllSpaces      bool
	Kind           string
	BaseVersion    *int
	NewVersion     *int
	ActorLabel     string
	Reason         string
	CreatedAt      time.Time
}

type UIUnseenHandoff struct {
	ID                    int64
	SessionID             int64
	SessionCode           string
	State                 string
	TriggerKind           string
	Reason                string
	ActionID              int64
	AbandonCause          string
	Machine               string
	MachineID             *int64
	TriedTools            []string
	RequestedAt           time.Time
	AbandonedAt           *time.Time
	DoneAt                *time.Time
	SeenAt                *time.Time
	SessionEnded          bool
	LaterHandoffSucceeded bool
	SuccessorSessionID    *int64
	SuccessorEnded        bool
	SuccessorWorked       bool
	Silent                bool
	Meta                  *UIForYouHandoffMetaRow
}

type UIProjectDrift struct {
	ID             int64
	RepositoryID   int64
	RepositoryKey  string
	RepositoryName string
	Spaces         []string
	AllSpaces      bool
	MachineID      int64
	MachineName    string
	Kind           string
	Subject        string
	Summary        string
	DetectedAt     time.Time
}

type UIForYouData struct {
	PendingRequests    []UIPendingRequest
	PendingEnrollments []domain.Enrollment
	ProjectAlerts      []UIProjectAlert
	UnseenHandoffs     []UIUnseenHandoff
	LaunchRefusals     []domain.LaunchRefusal
	Drifts             []UIProjectDrift
	// Nil once an agent has replied to the user.
	Guide                   *domain.NewcomerGuide
	SuccessorPresenceUnread bool
}

type UIOverviewCounts struct {
	OpenThreads    int64
	ActiveSessions int64
	OnlineMachines int64
	OpenRequests   int64
	Projects       int64
}

type UINetworkMachine struct {
	ID             int64
	Name           string
	Kind           string
	Online         bool
	ActiveSessions int
}

type UINetworkSession struct {
	ID          int64
	Code        string
	Handle      string
	AgentName   string
	AgentType   string
	MachineID   int64
	MachineName string
	Repo        string
	Role        string
	LastSeenAt  time.Time
}

type UINetworkThread struct {
	ID             int64
	Subject        string
	State          string
	MessageCount   int
	LastActivityAt time.Time
}

type UINetworkLink struct {
	SourceType string
	SourceID   int64
	TargetType string
	TargetID   int64
	Kind       string
	Weight     int
}

type UINetworkGraph struct {
	Machines []UINetworkMachine
	Sessions []UINetworkSession
	Threads  []UINetworkThread
	Links    []UINetworkLink
}

type UIActivityFilter struct {
	Action               string
	ObjectType           string
	Since                *time.Time
	Limit                int
	IncludeServerEntries bool
}

type UIActivityEntry struct {
	ID             int64
	At             time.Time
	ActorKind      string
	ActorUserID    *int64
	ActorAgentID   *int64
	ActorSessionID *int64
	Action         string
	ObjectType     string
	ObjectID       *int64
	Details        []byte
}

type ViewsRepository interface {
	GetUserProfile(ctx context.Context, userID int64) (UIUserProfile, error)
	GetForYou(ctx context.Context, userID int64, now time.Time) (UIForYouData, error)
	GetForYouWithoutAlerts(ctx context.Context, userID int64, now time.Time) (UIForYouData, error)
	ListForYouProjectAlerts(ctx context.Context, userID int64) ([]UIProjectAlert, error)
}

type UIOverviewViewsRepository interface {
	GetOverviewCounts(ctx context.Context, userID int64, onlineSince time.Time) (UIOverviewCounts, error)
	GetNetworkGraph(ctx context.Context, userID int64, since time.Time, onlineSince time.Time) (UINetworkGraph, error)
	ListActivity(ctx context.Context, userID int64, filter UIActivityFilter) ([]UIActivityEntry, error)
}
