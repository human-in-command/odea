package orchestration

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// LaunchRepository persists session launch threads, briefs, actions, and
// alive-chain lookups.
type LaunchRepository interface {
	CreateLaunchThread(ctx context.Context, ownerUserID int64, actor domain.Actor, subject, goal, access string, now time.Time) (int64, error)
	PostLaunchBriefMessage(ctx context.Context, threadID, ownerUserID int64, actor domain.Actor, brief, summary string, now time.Time) (int64, error)
	CreateAction(ctx context.Context, a domain.Action) (domain.Action, error)
	// FindAliveChainLaunch returns the newest Odea-chosen launch of the same
	// requester, thread and role whose chain is still alive: a launch requested
	// or in progress, or a finished launch whose session is open and has not
	// finished its initial turn.
	FindAliveChainLaunch(ctx context.Context, requesterKind domain.RequesterKind, requesterAgentID, requesterSessionID *int64, threadID int64, role string, now time.Time) (domain.Action, bool, error)
}

// SpawnAttachRepository attaches spawned sessions to unattached spawn actions
// and auto-joins them to launch threads.
type SpawnAttachRepository interface {
	FindUnattachedSpawnActionBySessionKey(ctx context.Context, machineID int64, sessionKey string) (domain.Action, error)
	AttachSessionToSpawnAction(ctx context.Context, actionID, sessionID int64) (bool, error)
	AutoJoinSpawnedSession(ctx context.Context, threadID, agentID, sessionID int64, addedBy *int64, briefMessageID int64, systemContent string, eventData []byte, now time.Time) (bool, int64, error)
}

// LaunchApprovalRepository loads and consumes human approval messages cited to
// authorize max-tier launches (--approved-by).
type LaunchApprovalRepository interface {
	GetLaunchApproval(ctx context.Context, messageID, launcherAgentID int64, launcherSessionID *int64) (domain.LaunchApproval, error)
	ConsumeLaunchApproval(ctx context.Context, messageID int64, purpose string, actionID, handoffID, agentID, sessionID *int64, now time.Time) (bool, error)
}
