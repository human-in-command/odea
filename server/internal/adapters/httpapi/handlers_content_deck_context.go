package httpapi

import (
	"context"
	"strings"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (rt *Router) lookupDeckActor(ctx context.Context, actor domain.Actor) (agentID int64, sessionID *int64, displayName string, err error) {
	if actor.Kind == domain.ActorOperator {
		if actor.UserID <= 0 {
			return 0, nil, "", domain.Conflict(apiv3.RefusalCode("no_user"), "This action requires a signed-in human operator.", "Sign in to the web interface.")
		}
		agID, handle, err := rt.ensureHumanAgent(ctx, actor)
		if err != nil {
			return 0, nil, "", err
		}
		name := rt.lookupHumanDisplayName(ctx, actor.UserID)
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

func (rt *Router) loadThreadForDeckAction(ctx context.Context, actor domain.Actor, threadID int64, requireOpen bool) (domain.ThreadSummary, error) {
	if actor.Kind == domain.ActorOperator {
		t, err := rt.loadVisibleThread(ctx, actor.UserID, threadID)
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
		ts, err := rt.readSessionDeckThread(ctx, actor, threadID)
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

func deckThreadClosedConflict() error {
	return domain.Conflict(apiv3.CodeThreadClosed, "This thread is closed or archived.", "Reopen the thread before modifying its documents.")
}

// readSessionDeckThread loads the thread a session works in through the
// content service.
func (rt *Router) readSessionDeckThread(ctx context.Context, actor domain.Actor, threadID int64) (domain.ThreadSummary, error) {
	if rt.deps.Content == nil {
		return domain.ThreadSummary{}, domain.NotFound(apiv3.CodeNotFound, "Database unavailable.", "Retry later.")
	}
	return rt.deps.Content.RequireThreadReadable(ctx, actor, threadID)
}
