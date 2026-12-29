package ui

import (
	"fmt"
	"net/http"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type adminThreadPendingRecipientJSON struct {
	Handle      string                             `json:"handle"`
	DisplayName string                             `json:"display_name"`
	Role        string                             `json:"role,omitempty"`
	State       apiv3.PendingRequestRecipientState `json:"state"`
}

type adminThreadPendingItemJSON struct {
	RequestID        int64                             `json:"request_id"`
	Recipients       []string                          `json:"recipients"`
	RecipientDetails []adminThreadPendingRecipientJSON `json:"recipient_details,omitempty"`
	Excerpt          string                            `json:"excerpt,omitempty"`
	CreatedAt        string                            `json:"created_at,omitempty"`
}

type adminThreadClosePendingJSON struct {
	Error   string                       `json:"error"`
	Message string                       `json:"message"`
	Hint    string                       `json:"hint"`
	Pending []adminThreadPendingItemJSON `json:"pending"`
}

type adminThreadClosedJSON struct {
	ID              int64                     `json:"id"`
	Subject         string                    `json:"subject"`
	Goal            *string                   `json:"goal"`
	State           domain.ThreadState        `json:"state"`
	ClosedAt        string                    `json:"closed_at"`
	ClosedReason    domain.ThreadClosedReason `json:"closed_reason"`
	Conclusion      *string                   `json:"conclusion"`
	SystemMessageID int64                     `json:"system_message_id"`
}

type adminThreadReopenedJSON struct {
	ID              int64              `json:"id"`
	Subject         string             `json:"subject"`
	Goal            *string            `json:"goal"`
	State           domain.ThreadState `json:"state"`
	ReopenedAt      string             `json:"reopened_at"`
	SystemMessageID int64              `json:"system_message_id"`
}

type adminThreadRenamedJSON struct {
	ID              int64              `json:"id"`
	Subject         string             `json:"subject"`
	Goal            *string            `json:"goal"`
	State           domain.ThreadState `json:"state"`
	Renamed         bool               `json:"renamed"`
	SystemMessageID *int64             `json:"system_message_id,omitempty"`
}

func (h *Handler) handleAdminCloseThread(w http.ResponseWriter, r *http.Request) {
	actor, err := h.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body closeThreadBody
	if r.Body != nil && r.ContentLength != 0 {
		if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
			httpx.WriteError(w, r, h.deps.Logger, err)
			return
		}
	}
	if !h.ensureThreadState(w, r) {
		return
	}
	res, pending, err := h.deps.ThreadState.CloseThreadFromInterface(r.Context(), actor, threadID, body.Conclusion, body.Confirm)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if len(pending) > 0 {
		httpx.WriteJSON(w, http.StatusConflict, buildAdminThreadClosePendingJSON(pending))
		return
	}

	h.PublishUIEvent(r.Context(), threadID, domain.LiveMessagePosted{ThreadID: threadID, MessageID: res.SystemMessageID})
	httpx.WriteJSON(w, http.StatusOK, adminThreadClosedJSON{
		ID:              threadID,
		Subject:         res.Thread.Subject,
		Goal:            optionalGoal(res.Thread.Goal),
		State:           domain.ThreadStateClosed,
		ClosedAt:        res.At.Format(time.RFC3339Nano),
		ClosedReason:    domain.ThreadClosedReasonOperator,
		Conclusion:      httpx.NullableStrPtr(res.Thread.Conclusion),
		SystemMessageID: res.SystemMessageID,
	})
}

func buildAdminThreadClosePendingJSON(pending []domain.PendingRequest) adminThreadClosePendingJSON {
	pendingList := make([]adminThreadPendingItemJSON, 0, len(pending))
	for _, item := range pending {
		details := make([]adminThreadPendingRecipientJSON, 0, len(item.RecipientDetails))
		for _, d := range item.RecipientDetails {
			details = append(details, adminThreadPendingRecipientJSON{
				Handle:      d.Handle,
				DisplayName: d.DisplayName,
				Role:        d.Role,
				State:       d.State,
			})
		}
		var createdAt string
		if !item.CreatedAt.IsZero() {
			createdAt = item.CreatedAt.UTC().Format(time.RFC3339Nano)
		}
		pendingList = append(pendingList, adminThreadPendingItemJSON{
			RequestID:        item.RequestID,
			Recipients:       item.Recipients,
			RecipientDetails: details,
			Excerpt:          item.Excerpt,
			CreatedAt:        createdAt,
		})
	}
	return adminThreadClosePendingJSON{
		Error:   string(apiv3.CodePendingRequests),
		Message: fmt.Sprintf("This thread still has %d open request(s).", len(pendingList)),
		Hint:    "Resolve the open requests first or retry with confirm=true.",
		Pending: pendingList,
	}
}

func (h *Handler) handleAdminReopenThread(w http.ResponseWriter, r *http.Request) {
	actor, err := h.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body reopenThreadBody
	if r.Body != nil && r.ContentLength != 0 {
		if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
			httpx.WriteError(w, r, h.deps.Logger, err)
			return
		}
	}
	if !h.ensureThreadState(w, r) {
		return
	}
	res, err := h.deps.ThreadState.ReopenThreadFromInterface(r.Context(), actor, threadID, body.Reason)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}

	h.PublishUIEvent(r.Context(), threadID, domain.LiveMessagePosted{ThreadID: threadID, MessageID: res.SystemMessageID})
	httpx.WriteJSON(w, http.StatusOK, adminThreadReopenedJSON{
		ID:              threadID,
		Subject:         res.Thread.Subject,
		Goal:            optionalGoal(res.Thread.Goal),
		State:           domain.ThreadStateOpen,
		ReopenedAt:      res.At.Format(time.RFC3339Nano),
		SystemMessageID: res.SystemMessageID,
	})
}

func (h *Handler) handleAdminRenameThread(w http.ResponseWriter, r *http.Request) {
	actor, err := h.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body renameThreadBody
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if !h.ensureThreadState(w, r) {
		return
	}
	res, err := h.deps.ThreadState.RenameThreadFromInterface(r.Context(), actor, threadID, body.Subject)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if !res.Renamed {
		httpx.WriteJSON(w, http.StatusOK, adminThreadRenamedJSON{
			ID:      threadID,
			Subject: res.Subject,
			Goal:    res.Goal,
			State:   domain.ThreadState(res.State),
			Renamed: false,
		})
		return
	}

	h.PublishUIEvent(r.Context(), threadID, domain.LiveMessagePosted{ThreadID: threadID, MessageID: res.SystemMessageID})
	systemMessageID := res.SystemMessageID
	httpx.WriteJSON(w, http.StatusOK, adminThreadRenamedJSON{
		ID:              threadID,
		Subject:         res.Subject,
		Goal:            res.Goal,
		State:           domain.ThreadState(res.State),
		Renamed:         true,
		SystemMessageID: &systemMessageID,
	})
}
