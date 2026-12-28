package content

import (
	"context"
	"encoding/json"
	"time"

	"odea/server/internal/domain"
)

// ThreadScopeRepository resolves thread summaries and participant/member scope.
type ThreadScopeRepository interface {
	GetThreadSummary(ctx context.Context, threadID int64) (domain.ThreadSummary, error)
	IsThreadParticipant(ctx context.Context, threadID, agentID int64) (bool, error)
	HasSessionTeamThreadScope(ctx context.Context, threadID, teamID, agentID int64, sessionID *int64) (bool, error)
	IsUserThreadMember(ctx context.Context, threadID, userID int64) (bool, error)
	IsNonGuestTeamMember(ctx context.Context, teamID, userID int64) (bool, error)
	IsAgentParticipantInAnyThread(ctx context.Context, agentID int64, threadIDs []int64) (bool, error)
}

// ThreadAgentRepository ensures human/guest agents and manages thread
// participants within content operations.
type ThreadAgentRepository interface {
	GetAgentOwnerUserID(ctx context.Context, agentID int64) (int64, error)
	EnsureHumanAgent(ctx context.Context, userID int64, login string, now time.Time) (int64, error)
	EnsureGuestAgent(ctx context.Context, ownerUserID int64, uniqueName string, now time.Time) (int64, error)
	AddThreadParticipant(ctx context.Context, threadID, agentID int64, sessionID *int64, role string, now time.Time) error
	ListActiveParticipantSessionIDs(ctx context.Context, threadID int64) ([]int64, error)
	ListOpenParticipantSessionIDs(ctx context.Context, threadID int64) ([]int64, error)
}

// ThreadMessageRepository appends and updates thread messages produced by
// content operations.
type ThreadMessageRepository interface {
	AppendThreadMessage(
		ctx context.Context,
		thread domain.ThreadSummary,
		kind string,
		authorAgent *int64,
		authorSession *int64,
		causedByAgent *int64,
		causedBySession *int64,
		content string,
		viewingDoc *int64,
		event *string,
		eventData json.RawMessage,
		now time.Time,
	) (int64, error)
	AppendThreadMessageWithReply(
		ctx context.Context,
		thread domain.ThreadSummary,
		kind string,
		authorAgent *int64,
		authorSession *int64,
		causedByAgent *int64,
		causedBySession *int64,
		content string,
		replyTo *int64,
		viewingDoc *int64,
		event *string,
		eventData json.RawMessage,
		now time.Time,
	) (int64, error)
	AppendThreadSystemMessage(
		ctx context.Context,
		thread domain.ThreadSummary,
		causedByAgent *int64,
		causedBySession *int64,
		content string,
		event string,
		eventData json.RawMessage,
		now time.Time,
	) (int64, error)
	UpdateMessageEventData(ctx context.Context, messageID int64, eventData json.RawMessage) error
}
