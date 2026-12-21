package ui

import (
	"fmt"
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (h *Handler) handleUITerminateSessionsBatch(w http.ResponseWriter, r *http.Request) {
	actor, err := h.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body struct {
		Sessions []int64 `json:"sessions"`
		Comment  string  `json:"comment"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if len(body.Sessions) == 0 || len(body.Sessions) > 50 {
		httpx.WriteError(w, r, h.deps.Logger, domain.InvalidInput(apiv3.CodeInvalidField, "Provide between 1 and 50 session IDs.", "Adjust the selection."))
		return
	}
	results := make([]TerminateBatchResult, 0, len(body.Sessions))
	doneCount := 0
	refusedCount := 0
	for _, sid := range body.Sessions {
		if h.deps.TerminateSession == nil {
			refusedCount++
			results = append(results, TerminateBatchResult{SessionID: sid, Status: 500, Code: "internal_error", Reason: "orchestration not configured"})
			continue
		}
		res, err := h.deps.TerminateSession(r.Context(), actor, sid, body.Comment)
		if err != nil {
			refusedCount++
			results = append(results, TerminateBatchResult{SessionID: sid, Status: httpStatusFromErr(err), Reason: err.Error()})
			continue
		}
		doneCount++
		results = append(results, TerminateBatchResult{SessionID: sid, OK: true, State: domain.ActionState(res.State), ActionID: &res.ID})
	}
	httpx.WriteJSON(w, http.StatusOK, TerminateBatchResponse{Results: results, Done: doneCount, Refused: refusedCount})
}

func (h *Handler) handleUIHandoffsBatch(w http.ResponseWriter, r *http.Request) {
	actor, err := h.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body struct {
		Sessions []int64 `json:"sessions"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if len(body.Sessions) == 0 || len(body.Sessions) > 10 {
		httpx.WriteError(w, r, h.deps.Logger, domain.InvalidInput(apiv3.CodeInvalidField, "Provide between 1 and 10 session IDs.", "Adjust the selection."))
		return
	}
	results := make([]HandoffBatchResult, 0, len(body.Sessions))
	doneCount := 0
	refusedCount := 0
	seen := make(map[int64]struct{})
	for _, sid := range body.Sessions {
		if _, dup := seen[sid]; dup {
			continue
		}
		seen[sid] = struct{}{}
		if h.deps.RequestHandoff == nil {
			refusedCount++
			results = append(results, HandoffBatchResult{SessionID: sid, Status: 500, Reason: "orchestration not configured"})
			continue
		}
		handoff, err := h.deps.RequestHandoff(r.Context(), actor, sid)
		if err != nil {
			refusedCount++
			results = append(results, HandoffBatchResult{SessionID: sid, Status: httpStatusFromErr(err), Reason: err.Error()})
			continue
		}
		doneCount++
		results = append(results, HandoffBatchResult{SessionID: sid, OK: true, HandoffID: &handoff.ID, State: domain.HandoffState(handoff.State)})
	}
	httpx.WriteJSON(w, http.StatusOK, HandoffBatchResponse{Results: results, Done: doneCount, Refused: refusedCount})
}

func (h *Handler) handleUIGetHandoffNote(w http.ResponseWriter, r *http.Request) {
	actor, err := h.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	handoffID, err := httpx.ParsePositiveID(r.PathValue("handoff_id"), "handoff_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if h.deps.UI == nil {
		httpx.WriteError(w, r, h.deps.Logger, fmt.Errorf("database pool not configured"))
		return
	}
	row, err := h.deps.UI.GetUIHandoffNote(r.Context(), actor, handoffID)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	noteText := httpx.DerefStrPtr(row.Note)
	httpx.WriteJSON(w, http.StatusOK, HandoffNoteResponse{
		ID:          handoffID,
		SessionID:   row.SessionID,
		State:       row.State,
		Body:        noteText,
		HandoffNote: noteText,
		DepositedAt: httpx.NullableTimeStr(row.DepositedAt),
	})
}
