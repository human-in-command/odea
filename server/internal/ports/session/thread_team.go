package session

import (
	"context"

	"odea/server/internal/domain"
)

type SessionThreadTeamRepository interface {
	ListThreadTeamMembers(ctx context.Context, threadID int64) ([]domain.ThreadTeamMember, error)
}
