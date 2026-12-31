package launch

import (
	"net/http"
	"strings"

	"odea/server/internal/adapters/httpapi/httpx"
	launchapp "odea/server/internal/app/launch"
	"odea/shared/apiv3"
)

func (h *Handler) handlePostConnectorOutOfCredit(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	var body outOfCreditBody
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	rawReset := strings.TrimSpace(body.ResetsAt)
	if rawReset == "" {
		rawReset = strings.TrimSpace(body.ResumesAt)
	}
	resetsAt, err := httpx.ParseOptionalTimestamp(rawReset, "resets_at")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	res, err := h.deps.Launches.ReportOutOfCredit(r.Context(), actor, launchapp.OutOfCreditInput{
		Provider:  body.Provider,
		Tool:      body.Tool,
		Scope:     body.Scope,
		Window:    body.Window,
		SessionID: body.SessionID,
		ResetsAt:  resetsAt,
		Detail:    body.Detail,
	})
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, apiv3.OutOfCreditResponse{
		Recorded:         res.Recorded,
		Provider:         res.Provider,
		Scope:            res.Scope,
		Window:           res.Window,
		SessionID:        res.SessionID,
		AutoSwitch:       res.AutoSwitchEnabled,
		FailoverEligible: res.FailoverEligible,
	})
}

func (h *Handler) handlePostConnectorTurnFailure(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	var body turnFailureBody
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	res, err := h.deps.Launches.ReportTurnFailure(r.Context(), actor, launchapp.TurnFailureInput{
		SessionKey: body.SessionKey, Cause: body.Cause, Kind: body.Kind, SignIn: body.SignIn, FirstTurn: body.FirstTurn, GaveUp: body.GaveUp,
		CredentialFingerprint: body.CredentialFingerprint,
	})
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, apiv3.TurnFailureResponse{Said: res.Said, Wait: res.Wait})
}

// handlePostConnectorTurnSuccess: a turn really succeeded — the only report
// that clears a 'turn' failure state on the session.
func (h *Handler) handlePostConnectorTurnSuccess(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	var body turnSuccessBody
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if err := h.deps.Launches.ReportTurnSuccess(r.Context(), actor, body.SessionKey, body.CredentialFingerprint); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, apiv3.TurnSuccessResponse{OK: true})
}
