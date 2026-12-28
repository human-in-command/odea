package ui

import (
	"context"
	"fmt"
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
)

type ThreadStateService interface {
	CloseThreadFromInterface(ctx context.Context, actor domain.Actor, threadID int64, conclusion string, confirm bool) (domain.ThreadStateChange, []domain.PendingRequest, error)
	ReopenThreadFromInterface(ctx context.Context, actor domain.Actor, threadID int64, reason string) (domain.ThreadStateChange, error)
	RenameThreadFromInterface(ctx context.Context, actor domain.Actor, threadID int64, subject string) (domain.ThreadRenameOutcome, error)
	SetThreadAccessFromInterface(ctx context.Context, actor domain.Actor, threadID int64, access string) (domain.ThreadAccessOutcome, error)
	OpenThreadToTeam(ctx context.Context, actor domain.Actor, threadID int64, confirm bool) error
	joinRequestAnswers
}

// joinRequestAnswers settles a pending join request from the interface.
type joinRequestAnswers interface {
	RejectJoinRequestByID(ctx context.Context, actor domain.Actor, requestID int64, reason string) (domain.RejectedEntryRequest, error)
	DismissJoinRequestByID(ctx context.Context, actor domain.Actor, requestID int64) error
}

func (h *Handler) ensureThreadState(w http.ResponseWriter, r *http.Request) bool {
	if h.deps.ThreadState != nil {
		return true
	}
	httpx.WriteError(w, r, h.deps.Logger, fmt.Errorf("messaging service not configured"))
	return false
}

func optionalGoal(goal string) *string {
	return httpx.NullableStrPtr(goal)
}
