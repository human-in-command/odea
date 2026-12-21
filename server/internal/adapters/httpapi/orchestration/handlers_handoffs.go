package orchestration

import (
	"net/http"
	"strings"

	"odea/server/internal/adapters/httpapi/httpx"
	orchestrationapp "odea/server/internal/app/orchestration"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type handoffDepositResponseJSON struct {
	Handoff HandoffJSON   `json:"handoff"`
	Action  *apiv3.Action `json:"action,omitempty"`
	Line    string        `json:"line"`
}

type handoffRequestResponseJSON struct {
	Handoff       HandoffJSON        `json:"handoff"`
	ID            int64              `json:"id"`
	Line          string             `json:"line"`
	LevelFallback *LevelFallbackJSON `json:"level_fallback,omitempty"`
}

func (h *Handler) handleDepositHandoffNote(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	sessionID, err := httpx.ParsePositiveID(r.PathValue("session_id"), "session_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body struct {
		Note string `json:"note"`
	}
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
	}
	resp := handoffDepositResponseJSON{
		Handoff: HandoffToJSON(handoff),
		Line:    line,
	}
	if act.ID > 0 {
		actJSON := ActionToJSON(act)
		resp.Action = &actJSON
	}
	httpx.WriteJSON(w, http.StatusOK, resp)
}

func (h *Handler) handleRequestHandoff(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	sessionID, err := h.ResolveSessionPathID(r.Context(), actor, r.PathValue("session_id"))
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body struct {
		Reason       string `json:"reason"`
		DelayMinutes int    `json:"delay_minutes"`
		Tool         string `json:"tool"`
		Model        string `json:"model"`
		Reasoning    string `json:"reasoning"`
		Effort       string `json:"effort"`
		Level        string `json:"level"`
		Confirm      bool   `json:"confirm"`
		// ConfirmExhausted approves the handoff toward an exhausted or
		// quota-paused subscription (409 account_exhausted otherwise, #912).
		ConfirmExhausted bool   `json:"confirm_exhausted"`
		HandoffNote      string `json:"handoff_note"`
		TriggerKind      string `json:"trigger_kind"`
		ApprovedBy       int64  `json:"approved_by"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	reasoning := strings.TrimSpace(body.Reasoning)
	if reasoning == "" {
		reasoning = strings.TrimSpace(body.Effort)
	}
	handoff, err := h.deps.Orchestration.RequestHandoff(r.Context(), actor, sessionID, orchestrationapp.RequestHandoffInput{
		Reason:           body.Reason,
		DelayMinutes:     body.DelayMinutes,
		Tool:             body.Tool,
		Model:            body.Model,
		Reasoning:        reasoning,
		Level:            body.Level,
		Confirm:          body.Confirm,
		ConfirmExhausted: body.ConfirmExhausted,
		HandoffNote:      body.HandoffNote,
		TriggerKind:      body.TriggerKind,
		ApprovedBy:       body.ApprovedBy,
	})
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	line := "handoff requested"
	if handoff.DueAt != nil {
		line = "writing its handoff note (before " + handoff.DueAt.UTC().Format("15:04 UTC") + ")"
	} else if handoff.State == domain.HandoffStateLaunch {
		line = "successor launch queued"
	}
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
	httpx.WriteJSON(w, http.StatusCreated, out)
}
