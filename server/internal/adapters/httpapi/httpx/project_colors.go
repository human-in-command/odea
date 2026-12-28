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
	if key == "" {
		return RepoColor{}
	}
	slots, colors := map[string]int{}, map[string]string{}
	for name, c := range registered {
		slots[name] = c.Slot
		if c.Color != nil {
			colors[name] = *c.Color
		}
	}
	slot, hex := domain.ProjectColor(key, slots, colors)
	out := RepoColor{Slot: slot}
	if hex != "" {
		out.Color = &hex
	}
	return out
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
