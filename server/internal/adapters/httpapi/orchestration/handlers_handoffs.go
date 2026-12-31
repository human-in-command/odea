package orchestration

import (
	"net/http"
	"strings"

	"odea/server/internal/adapters/httpapi/httpx"
	orchestrationapp "odea/server/internal/app/orchestration"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type handoffDepositResponseJSON = apiv3.HandoffDepositResponse

type handoffRequestResponseJSON = apiv3.HandoffRequestResponse

func (h *Handler) handleDepositHandoffNote(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	sessionID, err := httpx.ParsePositiveID(r.PathValue("session_id"), "session_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body handoffNoteBody
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	handoff, act, err := h.deps.Orchestration.DepositHandoffNote(r.Context(), actor, sessionID, body.Note)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	line := "Handoff note deposited; successor launch queued."
	if handoff.State == domain.HandoffStateHibernated {
		line = "Handoff note deposited; session hibernated until the next message or wake-up."
	} else if handoff.State == domain.HandoffStateNote && act.ID == 0 {
		line = "Handoff note deposited; successor launch queued for owner pace."
	}
	resp := handoffDepositResponseJSON{
		Handoff: HandoffToJSON(handoff),
		Line:    line,
	}
	if act.ID > 0 {
		actJSON := httpx.ActionToJSON(act)
		resp.Action = &actJSON
	}
	httpx.WriteJSON(w, http.StatusOK, resp)
}

func (h *Handler) handleRequestHandoff(w http.ResponseWriter, r *http.Request) {
	// The session is resolved before the body is read, as the public route always did.
	sessionID, ok := h.resolveHandoffSession(w, r)
	if !ok {
		return
	}
	var body handoffBody
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	h.requestHandoff(w, r, sessionID, orchestrationapp.RequestHandoffInput{
		Reason:           body.Reason,
		DelayMinutes:     body.DelayMinutes,
		Tool:             body.Tool,
		Model:            body.Model,
		Reasoning:        httpx.FirstNonEmpty(strings.TrimSpace(body.Reasoning), strings.TrimSpace(body.Effort)),
		Level:            body.Level,
		PromptCacheTTL:   body.PromptCacheTTL,
		Confirm:          body.Confirm,
		ConfirmExhausted: body.ConfirmExhausted,
		HandoffNote:      body.HandoffNote,
		TriggerKind:      body.TriggerKind,
		ApprovedBy:       body.ApprovedBy,
		ToolAccountID:    namedAccountID(body.ToolAccountID),
	})
}

func (h *Handler) handleUIRequestHandoff(writer http.ResponseWriter, request *http.Request) {
	sessionID, ok := h.resolveHandoffSession(writer, request)
	if !ok {
		return
	}
	var body uiHandoffBody
	if err := httpx.DecodeJSON(writer, request, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	h.requestHandoff(writer, request, sessionID, orchestrationapp.RequestHandoffInput{
		Reason:           body.Reason,
		DelayMinutes:     body.DelayMinutes,
		Tool:             body.Tool,
		Model:            body.Model,
		Reasoning:        strings.TrimSpace(body.Reasoning),
		Level:            body.Level,
		PromptCacheTTL:   body.PromptCacheTTL,
		Confirm:          body.Confirm,
		ConfirmExhausted: body.ConfirmExhausted,
		HandoffNote:      body.HandoffNote,
		TriggerKind:      body.TriggerKind,
		ApprovedBy:       body.ApprovedBy,
		ToolAccountID:    namedAccountID(body.ToolAccountID),
	})
}

func namedAccountID(id *int64) int64 {
	if id == nil {
		return 0
	}
	return *id
}

func (h *Handler) resolveHandoffSession(writer http.ResponseWriter, request *http.Request) (int64, bool) {
	actor, _ := httpx.ActorFromContext(request.Context())
	sessionID, err := h.ResolveSessionPathID(request.Context(), actor, request.PathValue("session_id"))
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return 0, false
	}
	return sessionID, true
}

func (h *Handler) requestHandoff(writer http.ResponseWriter, request *http.Request, sessionID int64, input orchestrationapp.RequestHandoffInput) {
	actor, _ := httpx.ActorFromContext(request.Context())
	handoff, err := h.deps.Orchestration.RequestHandoff(request.Context(), actor, sessionID, input)
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	line := domain.HandoffRequestLine(handoff)
	fallback := orchestrationapp.HandoffLevelFallback(handoff)
	if fallback != nil {
		line += "\n" + fallback.Line()
	}
	out := handoffRequestResponseJSON{
		Handoff: HandoffToJSON(handoff),
		ID:      handoff.ID,
		Line:    line,
	}
	if fallback != nil {
		fallbackJSON := LevelFallbackToJSON(fallback)
		out.LevelFallback = &fallbackJSON
	}
	httpx.WriteJSON(writer, http.StatusCreated, out)
}
