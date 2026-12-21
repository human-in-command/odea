package messaging

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// OfflineInvitationInput describes an invitation addressed to an agent that has
// no live session: it waits for the agent's next session.
type OfflineInvitationInput struct {
	ThreadID       int64
	AgentID        int64
	InvitedBy      *int64
	InvitedByKind  string
	InvitedByLabel string
	IncludeHistory bool
	ReadsFrom      int64
	CreatedAt      time.Time
	ExpiresAt      time.Time
}

// PendingAgentInviteRepository manages pending team agent invitations.
type PendingAgentInviteRepository interface {
	CreateOrReusePendingAgentInvite(ctx context.Context, inv domain.PendingAgentInvite) (domain.PendingAgentInvite, bool, error)
	GetPendingAgentInvite(ctx context.Context, inviteID int64) (domain.PendingAgentInvite, error)
	DecidePendingAgentInvite(ctx context.Context, inviteID int64, newState string, decidedBy int64, at time.Time) (bool, error)
	CancelPendingAgentInvitesForThread(ctx context.Context, threadID int64, at time.Time) error
}

// OfflineInvitationRepository manages invitations waiting for an agent's next session.
type OfflineInvitationRepository interface {
	AgentHasLiveSession(ctx context.Context, agentID int64) (bool, error)
	CreateOfflineInvitation(ctx context.Context, in OfflineInvitationInput) (id int64, created bool, err error)
	SetOfflineInvitationMessage(ctx context.Context, id, messageID int64) error
}
