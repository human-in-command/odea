package httpx

import (
	"context"

	"odea/server/internal/domain"
)

type RepoColor struct {
	Slot  int
	Color *string
}

func ProjectColor(registered map[string]RepoColor, key string) RepoColor {
	if c, ok := registered[key]; ok {
		return c
	}
	if key == "" {
		return RepoColor{}
	}
	return RepoColor{Slot: domain.RepoColorSlotFromKey(key)}
}

func ProjectColorKey(displayName, canonicalKey string) string {
	return domain.ProjectIslandKey(domain.ProjectIndexRepo{DisplayName: displayName, CanonicalKey: canonicalKey})
}

func (rd *ReadModel) RepoColors(ctx context.Context, userID int64) map[string]RepoColor {
	if rd == nil || rd.UI == nil || userID <= 0 {
		return map[string]RepoColor{}
	}
	return rd.UI.RepoColors(ctx, userID)
}
