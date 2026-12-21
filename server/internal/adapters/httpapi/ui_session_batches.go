package httpapi

import (
	"fmt"
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
	orchestrationapp "odea/server/internal/app/orchestration"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (rt *Router) handleUITerminateSessionsBatch(w http.ResponseWriter, r *http.Request) {
	actor, err := rt.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	var body struct {
		Sessions []int64 `json:"sessions"`
		Comment  string  `json:"comment"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	if len(body.Sessions) == 0 || len(body.Sessions) > 50 {
		httpx.WriteError(w, r, rt.deps.Logger, domain.InvalidInput(apiv3.CodeInvalidField, "Provide between 1 and 50 session IDs.", "Adjust the selection."))
		return
	}
	results := make([]uiTerminateBatchResult, 0, len(body.Sessions))
	doneCount := 0
	refusedCount := 0
	for _, sid := range body.Sessions {
		if rt.deps.Orchestration == nil {
			refusedCount++
			results = append(results, uiTerminateBatchResult{SessionID: sid, Status: 500, Code: "internal_error", Reason: "orchestration not configured"})
			continue
		}
		res, err := rt.deps.Orchestration.TerminateSession(r.Context(), actor, sid, body.Comment)
		if err != nil {
			refusedCount++
			results = append(results, uiTerminateBatchResult{SessionID: sid, Status: httpStatusFromErr(err), Reason: err.Error()})
			continue
		}
		doneCount++
		results = append(results, uiTerminateBatchResult{SessionID: sid, OK: true, State: domain.ActionState(res.State), ActionID: &res.ID})
	}
	httpx.WriteJSON(w, http.StatusOK, uiTerminateBatchResponse{Results: results, Done: doneCount, Refused: refusedCount})
}

func (rt *Router) handleUIHandoffsBatch(w http.ResponseWriter, r *http.Request) {
	actor, err := rt.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	var body struct {
		Sessions []int64 `json:"sessions"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	if len(body.Sessions) == 0 || len(body.Sessions) > 10 {
		httpx.WriteError(w, r, rt.deps.Logger, domain.InvalidInput(apiv3.CodeInvalidField, "Provide between 1 and 10 session IDs.", "Adjust the selection."))
		return
	}
	results := make([]uiHandoffBatchResult, 0, len(body.Sessions))
	doneCount := 0
	refusedCount := 0
	seen := make(map[int64]struct{})
	for _, sid := range body.Sessions {
		if _, dup := seen[sid]; dup {
			continue
		}
		seen[sid] = struct{}{}
		if rt.deps.Orchestration == nil {
			refusedCount++
			results = append(results, uiHandoffBatchResult{SessionID: sid, Status: 500, Reason: "orchestration not configured"})
			continue
		}
		h, err := rt.deps.Orchestration.RequestHandoff(r.Context(), actor, sid, orchestrationapp.RequestHandoffInput{})
		if err != nil {
			refusedCount++
			results = append(results, uiHandoffBatchResult{SessionID: sid, Status: httpStatusFromErr(err), Reason: err.Error()})
			continue
		}
		doneCount++
		results = append(results, uiHandoffBatchResult{SessionID: sid, OK: true, HandoffID: &h.ID, State: domain.HandoffState(h.State)})
	}
	httpx.WriteJSON(w, http.StatusOK, uiHandoffBatchResponse{Results: results, Done: doneCount, Refused: refusedCount})
}

func (rt *Router) handleUIGetHandoffNote(w http.ResponseWriter, r *http.Request) {
	actor, err := rt.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	handoffID, err := httpx.ParsePositiveID(r.PathValue("handoff_id"), "handoff_id")
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	if rt.deps.UI == nil {
		httpx.WriteError(w, r, rt.deps.Logger, fmt.Errorf("database pool not configured"))
		return
	}
	row, err := rt.deps.UI.GetUIHandoffNote(r.Context(), actor, handoffID)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	noteText := httpx.DerefStrPtr(row.Note)
	httpx.WriteJSON(w, http.StatusOK, uiHandoffNoteResponse{
		ID:          handoffID,
		SessionID:   row.SessionID,
		State:       row.State,
		Body:        noteText,
		HandoffNote: noteText,
		DepositedAt: nilableTimeStr(row.DepositedAt),
	})
}
