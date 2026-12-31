package handoff

import "context"

type AuthzRepository interface {
	TakesPartInTeamThread(ctx context.Context, sessionID int64) (bool, error)
}
