package launch

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type LaunchRepository interface {
	CreateLaunchThread(ctx context.Context, ownerUserID int64, actor domain.Actor, subject, goal, access string, now time.Time) (int64, error)
	PostLaunchBriefMessage(ctx context.Context, threadID, ownerUserID int64, actor domain.Actor, brief, summary string, now time.Time) (int64, error)
	CreateAction(ctx context.Context, a domain.Action) (domain.Action, error)
	FindAliveChainLaunch(ctx context.Context, requesterKind domain.RequesterKind, requesterAgentID, requesterSessionID *int64, threadID int64, role string, now time.Time) (domain.Action, bool, error)
	ListRoleHolders(ctx context.Context, ownerUserID, threadID int64, role string) ([]domain.RoleHolder, error)
}

type LaunchApprovalRepository interface {
	GetLaunchApproval(ctx context.Context, messageID, launcherAgentID int64, launcherSessionID *int64) (domain.LaunchApproval, error)
	ConsumeLaunchApproval(ctx context.Context, messageID int64, purpose string, actionID, handoffID, agentID, sessionID *int64, now time.Time) (bool, error)
}
