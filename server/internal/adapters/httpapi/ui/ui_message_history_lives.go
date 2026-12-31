package ui

import (
	"context"
	"slices"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	uiapp "odea/server/internal/app/ui"
	"odea/server/internal/domain"
)

type historyLives struct {
	Sessions []historyLife `json:"sessions"`
}

type historyLife struct {
	SessionID     int64                     `json:"session_id"`
	SessionCode   string                    `json:"session_code"`
	StartedAt     string                    `json:"started_at"`
	EndedAt       *string                   `json:"ended_at"`
	SuccessorCode *string                   `json:"successor_code"`
	SuccessorID   int64                     `json:"successor_session_id,omitempty"`
	Succession    *domain.SessionSuccession `json:"succession"`
	HibernatedAt  *string                   `json:"hibernated_at"`
	WokenAt       *string                   `json:"woken_at"`
	Efforts       []historyEffort           `json:"efforts"`
}

type historyEffort struct {
	At     string                `json:"at"`
	Effort string                `json:"effort"`
	Level  domain.CognitiveLevel `json:"level,omitempty"`
}

func (h *Handler) buildHistoryLives(ctx context.Context, userID int64, since, until time.Time, contextMode string, unread *uiapp.UnreadParts) (*historyLives, error) {
	sessions, err := h.deps.UI.ListLifeSessions(ctx, userID, since, until)
	if err != nil {
		return nil, err
	}
	if contextMode != "" && contextMode != domain.SpaceKeyAll {
		ids := make([]int64, 0, len(sessions))
		for _, s := range sessions {
			ids = append(ids, s.ID)
		}
		spaces, spacesUnread := h.LoadSessionSpaces(ctx, userID, ids)
		unread.Add(spacesUnread...)
		sessions = slices.DeleteFunc(sessions, func(s domain.LifeSession) bool {
			return !domain.SpaceSetVisible(spaces[s.ID], contextMode)
		})
	}
	lives, err := h.deps.UI.BuildSessionLives(ctx, userID, sessions, since, until)
	if err != nil {
		return nil, err
	}
	choices := h.reads().LoadUserLevelModelChoicesByOwners(ctx, []int64{userID})[userID]
	overrides := h.reads().LoadUserLevelOverridesByOwners(ctx, []int64{userID})[userID]
	domain.ResolveLifeEffortLevels(lives, choices, overrides)
	return historyLivesOf(lives), nil
}

func historyLivesOf(lives []domain.SessionLife) *historyLives {
	stamp := func(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }
	optional := func(t *time.Time) *string {
		if t == nil {
			return nil
		}
		return httpx.PtrOf(stamp(*t))
	}
	out := &historyLives{Sessions: make([]historyLife, 0, len(lives))}
	for _, l := range lives {
		item := historyLife{
			SessionID:     l.ID,
			SessionCode:   l.Code,
			SuccessorID:   l.SuccessorID,
			StartedAt:     stamp(l.StartedAt),
			EndedAt:       optional(l.EndedAt),
			SuccessorCode: httpx.NullableStrPtr(l.SuccessorCode),
			HibernatedAt:  optional(l.HibernatedAt),
			WokenAt:       optional(l.WokenAt),
			Efforts:       make([]historyEffort, 0, len(l.Efforts)),
		}
		if l.Succession != "" {
			item.Succession = httpx.PtrOf(l.Succession)
		}
		for _, e := range l.Efforts {
			item.Efforts = append(item.Efforts, historyEffort{At: stamp(e.At), Effort: e.Effort, Level: domain.CognitiveLevel(e.Level)})
		}
		out.Sessions = append(out.Sessions, item)
	}
	return out
}
