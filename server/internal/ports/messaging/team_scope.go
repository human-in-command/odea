package messaging

import (
	"context"
	"time"
)

// TeamMembershipRepository queries user team memberships.
type TeamMembershipRepository interface {
	ListUserTeamIDs(ctx context.Context, userID int64) ([]int64, error)
	IsTeamMember(ctx context.Context, teamID, userID int64) (bool, error)
	UsersShareTeam(ctx context.Context, userA, userB int64) (bool, error)
}

// ThreadGrantRepository checks and mutates thread-level participant and agent grants.
type ThreadGrantRepository interface {
	UserHasAdmittedAgentInThread(ctx context.Context, threadID, userID int64) (bool, error)
	UserIsHumanParticipantInThread(ctx context.Context, threadID, userID int64) (bool, error)
	HasActiveThreadAgentGrant(ctx context.Context, threadID, agentID int64) (bool, error)
	GrantThreadAgent(ctx context.Context, threadID, agentID, grantedBy int64, at time.Time) error
	RevokeThreadAgentGrants(ctx context.Context, threadID int64, revokedBy *int64, at time.Time) error
}
