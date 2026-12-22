package messaging

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type threadDecisionResponse = apiv3.ThreadDecision

type decisionSaidByResponse = apiv3.DecisionSaidBy

type threadDecisionListResponse = apiv3.ThreadDecisionListResponse

// threadDecisionRow is one decision joined with the names the wire shape needs.
type threadDecisionRow struct {
	ID, ThreadID  int64
	Kind, Text    string
	SaidByHuman   bool
	MessageID     *int64
	CreatedAt     time.Time
	AuthorID      int64
	AuthorName    *string
	AuthorMachine *string
	SessionCode   string
	SaidByID      int64
	SaidByName    *string
	SaidByMachine *string

	CitesAutomaticAnswer bool
}

func decisionAuthorHandle(r threadDecisionRow, name httpx.AgentNamer) *string {
	if r.AuthorName == nil || *r.AuthorName == "" {
		return nil
	}
	h := *r.AuthorName
	if r.AuthorMachine != nil && *r.AuthorMachine != "" {
		h += "@" + *r.AuthorMachine
		if r.SessionCode != "" {
			h += "#" + r.SessionCode
		}
	}
	h = name(r.AuthorID, h)
	return &h
}

func decisionSaidBy(r threadDecisionRow, name httpx.AgentNamer) *decisionSaidByResponse {
	if r.SaidByName == nil || *r.SaidByName == "" {
		return nil
	}
	sb := &decisionSaidByResponse{Name: *r.SaidByName}
	if r.SaidByMachine != nil && *r.SaidByMachine != "" {
		sb.Machine = *r.SaidByMachine
		sb.Handle = *r.SaidByName + "@" + *r.SaidByMachine
		if shown := name(r.SaidByID, sb.Handle); shown != sb.Handle {
			sb.Name, sb.Machine, sb.Handle = shown, "", shown
		}
	}
	return sb
}

func threadDecisionToJSON(actor domain.Actor, r threadDecisionRow, name httpx.AgentNamer) threadDecisionResponse {
	return threadDecisionResponse{
		Author:      decisionAuthorHandle(r, name),
		Automatic:   domain.AutomaticField(actor, r.CitesAutomaticAnswer),
		CreatedAt:   r.CreatedAt.UTC().Format(time.RFC3339Nano),
		ID:          r.ID,
		Kind:        domain.DecisionKind(r.Kind),
		MessageID:   r.MessageID,
		SaidBy:      decisionSaidBy(r, name),
		SaidByHuman: r.SaidByHuman,
		Text:        r.Text,
		ThreadID:    r.ThreadID,
	}
}

func (h *Handler) queryThreadDecisions(ctx context.Context, actor domain.Actor, threadID int64, limit int) ([]threadDecisionResponse, int) {
	items, total, _ := h.queryThreadDecisionsPage(ctx, actor, threadID, 0, limit)
	return items, total
}

func (h *Handler) queryThreadDecisionsPage(ctx context.Context, actor domain.Actor, threadID int64, afterID int64, limit int) ([]threadDecisionResponse, int, bool) {
	items := make([]threadDecisionResponse, 0)
	if h.deps.Messaging == nil || threadID <= 0 {
		return items, 0, false
	}
	if limit <= 0 {
		limit = 50
	}
	if limit > 500 {
		limit = 500
	}
	total, err := h.deps.Messaging.CountThreadDecisions(ctx, threadID)
	if err != nil || total == 0 {
		return items, 0, false
	}
	raws, err := h.deps.Messaging.ListThreadDecisionRows(ctx, threadID, afterID, limit+1)
	if err != nil {
		return items, total, false
	}
	loaded := make([]threadDecisionRow, 0, len(raws))
	ids := make([]int64, 0, 2*len(raws))
	for _, r := range raws {
		loaded = append(loaded, threadDecisionRow{
			ID:            r.ID,
			ThreadID:      r.ThreadID,
			Kind:          r.Kind,
			Text:          r.Text,
			SaidByHuman:   r.SaidByHuman,
			MessageID:     r.MessageID,
			CreatedAt:     r.CreatedAt,
			AuthorID:      r.AuthorID,
			AuthorName:    r.AuthorName,
			AuthorMachine: r.AuthorMachine,
			SessionCode:   r.SessionCode,
			SaidByID:      r.SaidByID,
			SaidByName:    r.SaidByName,
			SaidByMachine: r.SaidByMachine,

			CitesAutomaticAnswer: r.CitesAutomaticAnswer,
		})
		ids = append(ids, r.AuthorID, r.SaidByID)
	}
	name := h.reads().AgentNamerFor(ctx, actor.UserID, ids...)
	for _, r := range loaded {
		items = append(items, threadDecisionToJSON(actor, r, name))
	}
	hasMore := len(items) > limit
	if hasMore {
		items = items[:limit]
	}
	return items, total, hasMore
}

func (h *Handler) handleListThreadDecisions(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if _, err := h.deps.Messaging.GetThread(r.Context(), actor, threadID); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	limit, err := httpx.ParseOptionalInt(r.URL.Query().Get("limit"), "limit")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if limit <= 0 {
		limit = 200
	}
	rawCursor := strings.TrimSpace(r.URL.Query().Get("after"))
	if rawCursor == "" {
		rawCursor = strings.TrimSpace(r.URL.Query().Get("cursor"))
	}
	var afterID int64
	if rawCursor != "" {
		afterID, err = httpx.ParsePositiveID(rawCursor, "after")
		if err != nil {
			httpx.WriteError(w, r, h.deps.Logger, err)
			return
		}
	}
	items, total, hasMore := h.queryThreadDecisionsPage(r.Context(), actor, threadID, afterID, limit)
	var nextCursor *string
	if hasMore && len(items) > 0 {
		c := strconv.FormatInt(items[len(items)-1].ID, 10)
		nextCursor = &c
	}
	httpx.WriteJSON(w, http.StatusOK, threadDecisionListResponse{
		HasMore:    hasMore,
		Items:      items,
		NextCursor: nextCursor,
		Total:      total,
	})
}
