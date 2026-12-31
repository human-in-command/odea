package launch

import (
	"context"
)

type SessionPathCandidateRow struct {
	ID     int64
	Handle string
	Code   string
	Role   string
	ByCode bool
	IsLive bool
}

type RoutingRepository interface {
	ListSessionPathCandidates(ctx context.Context, ownerUserID int64, code, handle string) ([]SessionPathCandidateRow, error)
	GetThreadSubject(ctx context.Context, threadID int64) (string, error)
}
