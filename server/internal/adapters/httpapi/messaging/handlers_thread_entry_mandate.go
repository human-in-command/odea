package messaging

import (
	"net/http"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
)

func (h *Handler) requireMessagingService(w http.ResponseWriter, r *http.Request) bool {
	if h.deps.Messaging != nil {
		return true
	}
	httpx.WriteError(w, r, h.deps.Logger, domain.NewRefusal(
		http.StatusServiceUnavailable,
		httpx.CodeServiceUnavailable,
		"Messaging service is not configured.",
		"Retry later or contact the operator.",
	))
	return false
}

type joinRequestFreeJSON struct {
	ThreadID int64    `json:"thread_id"`
	Free     bool     `json:"free"`
	Warned   []string `json:"warned"`
}

type joinRequestCreatedJSON struct {
	ID        int64    `json:"id"`
	ThreadID  int64    `json:"thread_id"`
	Free      bool     `json:"free"`
	Channel   string   `json:"channel"`
	Warned    []string `json:"warned"`
	Reason    string   `json:"reason"`
	CreatedAt string   `json:"created_at"`
}

type threadJoinRejectedJSON struct {
	OK         bool    `json:"ok"`
	ThreadID   int64   `json:"thread_id"`
	RejectedID int64   `json:"rejected_id"`
	Warned     string  `json:"warned"`
	Reason     *string `json:"reason"`
}

func (h *Handler) handleCreateJoinRequest(w http.ResponseWriter, r *http.Request) {
	if !h.requireMessagingService(w, r) {
		return
	}
	actor, _ := httpx.ActorFromContext(r.Context())
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body struct {
		Reason string `json:"reason"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}

	res, err := h.deps.Messaging.CreateJoinRequest(r.Context(), actor, threadID, body.Reason)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if res.Free {
		httpx.WriteJSON(w, http.StatusCreated, joinRequestFreeJSON{
			ThreadID: res.ThreadID,
			Free:     true,
			Warned:   res.Warned,
		})
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, joinRequestCreatedJSON{
		ID:        res.ID,
		ThreadID:  res.ThreadID,
		Free:      false,
		Channel:   res.Channel,
		Warned:    res.Warned,
		Reason:    res.Reason,
		CreatedAt: res.CreatedAt.UTC().Format(time.RFC3339Nano),
	})
}

func (h *Handler) handleRejectJoinRequest(w http.ResponseWriter, r *http.Request) {
	if !h.requireMessagingService(w, r) {
		return
	}
	actor, _ := httpx.ActorFromContext(r.Context())
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body struct {
		Target string `json:"target"`
		Reason string `json:"reason"`
	}
	if r.Body != nil && r.ContentLength != 0 {
		if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
			httpx.WriteError(w, r, h.deps.Logger, err)
			return
		}
	}

	res, err := h.deps.Messaging.RejectJoinRequest(r.Context(), actor, threadID, body.Target, body.Reason)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, threadJoinRejectedJSON{
		OK:         true,
		ThreadID:   res.ThreadID,
		RejectedID: res.RejectedID,
		Warned:     res.Warned,
		Reason:     httpx.NullableStrPtr(res.Reason),
	})
}

func (h *Handler) handleTakeThreadMandate(w http.ResponseWriter, r *http.Request) {
	if !h.requireMessagingService(w, r) {
		return
	}
	actor, _ := httpx.ActorFromContext(r.Context())
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body struct {
		HumanSpokeAt string `json:"human_spoke_at"`
		Line         string `json:"line"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}

	res, err := h.deps.Messaging.TakeThreadMandate(r.Context(), actor, threadID, body.HumanSpokeAt, body.Line)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	view := h.buildThreadDetailJSON(r.Context(), actor, res.Thread)
	view.SystemMessageID = &res.SystemMessageID
	httpx.WriteJSON(w, http.StatusOK, view)
}
