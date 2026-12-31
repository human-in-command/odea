package auth

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type CreateAgentFeedbackParams struct {
	OwnerUserID *int64
	SessionID   *int64
	ActorHandle string
	Category    string
	Title       string
	Detail      string
	Command     string
	ThreadID    *int64
}

type AgentFeedbackRow struct {
	ID          int64
	OwnerUserID *int64
	SessionID   *int64
	ActorHandle string
	Category    string
	Title       string
	Detail      string
	Command     string
	ThreadID    *int64
	Status      string
	TriageNote  string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// Carries no handoff_note body.
type AdminHandoffRecentRow struct {
	ID                 int64
	SessionID          int64
	AgentID            int64
	State              string
	RequesterKind      domain.RequesterKind
	RequesterHandle    string
	EndMode            string
	Reason             string
	RequestedAt        time.Time
	DepositedAt        *time.Time
	DoneAt             *time.Time
	SuccessorSessionID *int64
}

type AdminHandoffsTelemetryRow struct {
	Total, Done, Abandoned, Pending int64
	AvgCompletionS                  float64
	Recent                          []AdminHandoffRecentRow
}

type AdminArbitrationCountRow struct {
	Key   string
	Count int64
}

type AdminArbitrationRecentRow struct {
	ID              int64
	OwnerUserID     int64
	Kind            string
	RequestedLevel  string
	ChosenTool      string
	ChosenModel     string
	AccountProvider string
	Reason          string
	RawQuota        []byte
	CreatedAt       time.Time
}

type AdminArbitrationTelemetryRow struct {
	Total  int64
	ByKind []AdminArbitrationCountRow
	ByTool []AdminArbitrationCountRow
	Recent []AdminArbitrationRecentRow
}

type AdminFeedbackTelemetryRow struct {
	OpenCount, TotalCount int64
	Recent                []AgentFeedbackRow
}

type AdminConsoleSystemStatsRow struct {
	DBOK                                               bool
	ActiveSessions, ActiveMachines, PendingEnrollments int64
}

type AdminConsoleUserRow struct {
	ID            int64
	Login         string
	DisplayName   string
	PlatformAdmin bool
	Kind          domain.AccountKind
	State         string
	CreatedAt     time.Time
	MachineCount  int64
	SessionCount  int64
}

type AdminConsoleOrgRow struct {
	ID                     int64
	Name                   string
	MemberCount, TeamCount int64
}

type AdminConsoleMachineRow struct {
	Name       string
	OwnerLogin string
	OwnerName  string
	Retired    bool
	Online     bool
	LastSeenAt *time.Time
}

type AgentFeedback interface {
	CreateAgentFeedback(ctx context.Context, p CreateAgentFeedbackParams) (AgentFeedbackRow, error)
	ListAgentFeedback(ctx context.Context, statusFilter string, limit int) ([]AgentFeedbackRow, error)
	UpdateAgentFeedback(ctx context.Context, id int64, status, triageNote *string) (AgentFeedbackRow, error)
}

type AdminTelemetry interface {
	GetHandoffsTelemetry(ctx context.Context, recentLimit int) (AdminHandoffsTelemetryRow, error)
	GetArbitrationTelemetry(ctx context.Context, recentLimit int) (AdminArbitrationTelemetryRow, error)
	GetFeedbackTelemetry(ctx context.Context, recentLimit int) (AdminFeedbackTelemetryRow, error)
	GetTechnicalDBTelemetry(ctx context.Context) (dbOK bool, incidents24h int64)
}

type AdminConsole interface {
	GetAdminConsoleSystemStats(ctx context.Context, now time.Time) AdminConsoleSystemStatsRow
	ListAdminConsoleUsers(ctx context.Context) ([]AdminConsoleUserRow, error)
	ListAdminConsoleOrganizations(ctx context.Context) ([]AdminConsoleOrgRow, error)
	ListAdminConsoleMachines(ctx context.Context, pulseCutoff time.Time) ([]AdminConsoleMachineRow, error)
	GetContentEncryptionUsage(ctx context.Context) ([]domain.ContentKeyUsageCount, error)
}
