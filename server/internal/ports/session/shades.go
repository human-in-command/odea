package session

import "context"

type SessionShadeRepository interface {
	ListSessionShades(ctx context.Context, userID int64, sessionIDs []int64) (map[string]int, error)
	ListSessionShadesByCode(ctx context.Context, userID int64, codes []string) (map[string]int, error)
	AssignSessionShade(ctx context.Context, sessionID int64) error
}
