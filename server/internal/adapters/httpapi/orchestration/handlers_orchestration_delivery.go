package orchestration

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	orchestrationapp "odea/server/internal/app/orchestration"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (h *Handler) handleConnectorActions(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	waitDur, err := httpx.ParseWaitSeconds(r.URL.Query().Get("wait"), 25*time.Second)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	// Long-poll endpoint: exempt from the server's default HTTP write deadline.
	_ = httpx.DisableWriteDeadline(w)

	res, err := h.deps.Orchestration.WaitConnectorActions(r.Context(), actor, r.URL.Query().Get("configuration"), waitDur)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	items := make([]apiv3.Action, 0, len(res.Actions))
	for _, a := range res.Actions {
		items = append(items, h.ConnectorActionToJSON(r.Context(), a))
	}
	resp := apiv3.ConnectorActionsResponse{
		Actions:    items,
		Items:      items,
		ServerTime: h.deps.Clock.Now().UTC().Format(time.RFC3339Nano),
	}
	// A connector rereads its configuration when this version changes.
	if res.ConfigVersion != "" {
		cfgVersion := res.ConfigVersion
		resp.Configuration = &cfgVersion
	}
	if sv := h.deps.ServedVersionForMachine(actor.MachineName); sv != "" {
		resp.ServedVersion = &sv
	}
	httpx.WriteJSON(w, http.StatusOK, resp)
}

func (h *Handler) handleConnectorActionResult(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	actionID, err := httpx.ParsePositiveID(r.PathValue("action_id"), "action_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body actionResultBody
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	state := strings.TrimSpace(body.State)
	if state == "" {
		state = strings.TrimSpace(body.Status)
	}
	if strings.EqualFold(state, "unsupported") {
		state = domain.ActionStateRejected
	}
	input := orchestrationapp.ActionResultInput{
		State:  state,
		Detail: strings.TrimSpace(body.Detail),
		Error:  strings.TrimSpace(body.Error),
	}
	rawResult := body.Result
	if len(rawResult) == 0 || string(rawResult) == "null" {
		rawResult = body.Data
	}
	if len(rawResult) > 0 && string(rawResult) != "null" {
		if err := json.Unmarshal(rawResult, &input.Result); err != nil {
			httpx.WriteError(w, r, h.deps.Logger, httpx.InvalidRawJSONBodyError(err))
			return
		}
	}
	if len(body.Data) > 0 && string(body.Data) != "null" {
		var probe map[string]json.RawMessage
		if err := json.Unmarshal(body.Data, &probe); err != nil {
			httpx.WriteError(w, r, h.deps.Logger, httpx.InvalidRawJSONBodyError(err))
			return
		}
	}
	updated, err := h.deps.Orchestration.ReportActionResult(r.Context(), actor, actionID, input)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, apiv3.ConnectorActionResultResponse{
		Action: httpx.ActionToJSON(updated),
	})
}

type listUIHandoffsResponseJSON struct {
	Handoffs []HandoffJSON `json:"handoffs"`
	Items    []HandoffJSON `json:"items"`
}

func (h *Handler) handleListUIHandoffs(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	q := r.URL.Query()
	includeSeen := q.Get("all") == "true" || q.Get("all") == "1" || q.Get("include_seen") == "true"
	limit, err := httpx.ParseOptionalInt(q.Get("limit"), "limit")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	list, err := h.deps.Orchestration.ListUIHandoffs(r.Context(), actor, includeSeen, limit)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	statuses, _ := h.deps.Orchestration.ListHandoffReturnStatuses(r.Context(), list, 0) // best effort: the list is served without the return statuses
	items := make([]HandoffJSON, 0, len(list))
	for _, item := range list {
		items = append(items, HandoffToJSON(item, statuses[item.ID]))
	}
	httpx.WriteJSON(w, http.StatusOK, listUIHandoffsResponseJSON{Handoffs: items, Items: items})
}

type markHandoffSeenResponseJSON struct {
	Handoff HandoffJSON `json:"handoff"`
	Seen    bool        `json:"seen"`
}

func (h *Handler) handleMarkHandoffSeen(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	handoffID, err := httpx.ParsePositiveID(r.PathValue("handoff_id"), "handoff_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	handoff, err := h.deps.Orchestration.MarkHandoffSeen(r.Context(), actor, handoffID)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var retStatus *domain.HandoffReturnStatus
	if handoff.State == domain.HandoffStateDone {
		if st, err := h.deps.Orchestration.GetHandoffReturnStatus(r.Context(), handoff.ID, 0); err == nil { // best effort: the handoff is marked seen, without its return status
			retStatus = st
		}
	}
	httpx.WriteJSON(w, http.StatusOK, markHandoffSeenResponseJSON{
		Handoff: HandoffToJSON(handoff, retStatus),
		Seen:    true,
	})
}
