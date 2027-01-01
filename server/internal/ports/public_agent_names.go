package ports

import (
	"context"

	"odea/server/internal/domain"
)

type PublicAgentNameResolver interface {
	ResolvePublicAgentNames(ctx context.Context, agentIDs []int64, sessionByAgent map[int64]int64) map[int64]domain.PublicAgentName
	ResolveThreadAgentIDsByRefs(ctx context.Context, threadID int64, handles []string, bareNames []string) []int64
}
