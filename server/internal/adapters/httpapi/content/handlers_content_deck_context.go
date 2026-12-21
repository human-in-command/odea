package content

import (
	"context"
	"strings"

	contentapp "odea/server/internal/app/content"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// LookupDeckActor resolves the acting agent ID, optional session ID, and display name.
func LookupDeckActor(
	ctx context.Context,
	actor domain.Actor,
	ensureHumanAgent func(context.Context, domain.Actor) (int64, string, error),
	lookupHumanDisplayName func(context.Context, int64) string,
) (agentID int64, sessionID *int64, displayName string, err error) {
	if actor.Kind == domain.ActorOperator {
		if actor.UserID <= 0 {
			return 0, nil, "", domain.Conflict(apiv3.RefusalCode("no_user"), "This action requires a signed-in human operator.", "Sign in to the web interface.")
		}
		agID, handle, err := ensureHumanAgent(ctx, actor)
		if err != nil {
			return 0, nil, "", err
		}
		name := lookupHumanDisplayName(ctx, actor.UserID)
		if name == "" {
			name = strings.Split(handle, "@")[0]
		}
		return agID, nil, name, nil
	}
	if actor.Kind == domain.ActorSession && actor.AgentID > 0 {
		var sid *int64
		if actor.SessionID > 0 {
			v := actor.SessionID
			sid = &v
		}
		name := actor.AgentName
		if name == "" {
			name = actor.SessionCode
		}
		return actor.AgentID, sid, name, nil
	}
	return 0, nil, "", domain.ErrUnauthorized
}

func (h *Handler) LookupDeckActor(ctx context.Context, actor domain.Actor) (agentID int64, sessionID *int64, displayName string, err error) {
	return LookupDeckActor(ctx, actor, h.deps.EnsureHumanAgent, h.deps.LookupHumanDisplayName)
}

// LoadThreadForDeckAction resolves and validates the target thread for a deck or thread mutation.
func LoadThreadForDeckAction(
	ctx context.Context,
	actor domain.Actor,
	threadID int64,
	requireOpen bool,
	loadVisibleThread func(context.Context, int64, int64) (domain.ThreadSummary, error),
	svc *contentapp.Service,
) (domain.ThreadSummary, error) {
	if actor.Kind == domain.ActorOperator {
		t, err := loadVisibleThread(ctx, actor.UserID, threadID)
		if err != nil {
			return domain.ThreadSummary{}, err
		}
		if requireOpen && t.State != "open" {
			return domain.ThreadSummary{}, deckThreadClosedConflict()
		}
		return domain.ThreadSummary{
			ID:          t.ID,
			OwnerUserID: t.OwnerUserID,
			TeamID:      t.TeamID,
			Subject:     t.Subject,
			State:       t.State,
		}, nil
	}
	if actor.Kind == domain.ActorSession && actor.AgentID > 0 {
		ts, err := readSessionDeckThread(ctx, actor, threadID, svc)
		if err != nil {
			return domain.ThreadSummary{}, err
		}
		if requireOpen && ts.State != "open" {
			return domain.ThreadSummary{}, deckThreadClosedConflict()
		}
		return ts, nil
	}
	return domain.ThreadSummary{}, domain.ErrUnauthorized
}

func (h *Handler) LoadThreadForDeckAction(ctx context.Context, actor domain.Actor, threadID int64, requireOpen bool) (domain.ThreadSummary, error) {
	return LoadThreadForDeckAction(ctx, actor, threadID, requireOpen, h.deps.LoadVisibleThread, h.deps.Content)
}

func deckThreadClosedConflict() error {
	return domain.Conflict(apiv3.CodeThreadClosed, "This thread is closed or archived.", "Reopen the thread before modifying its documents.")
}

// readSessionDeckThread loads the thread a session works in through the
// content service.
func readSessionDeckThread(ctx context.Context, actor domain.Actor, threadID int64, svc *contentapp.Service) (domain.ThreadSummary, error) {
	if svc == nil {
		return domain.ThreadSummary{}, domain.NotFound(apiv3.CodeNotFound, "Database unavailable.", "Retry later.")
	}
	return svc.RequireThreadReadable(ctx, actor, threadID)
}
