package launch

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	launchapp "odea/server/internal/app/launch"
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

	res, err := h.deps.Launches.WaitConnectorActions(r.Context(), actor, r.URL.Query().Get("configuration"), waitDur)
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
	input, err := actionResultInput(body)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	updated, err := h.deps.Launches.ReportActionResult(r.Context(), actor, actionID, input)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, apiv3.ConnectorActionResultResponse{
		Action: httpx.ActionToJSON(updated),
	})
}

func actionResultInput(body actionResultBody) (launchapp.ActionResultInput, error) {
	state := strings.TrimSpace(body.State)
	if state == "" {
		state = strings.TrimSpace(body.Status)
	}
	if strings.EqualFold(state, "unsupported") {
		state = domain.ActionStateRejected
	}
	input := launchapp.ActionResultInput{
		State:  state,
		Detail: strings.TrimSpace(body.Detail),
		Error:  strings.TrimSpace(body.Error),

		ReasonCode: strings.TrimSpace(body.ReasonCode),
	}
	rawResult := body.Result
	if len(rawResult) == 0 || string(rawResult) == "null" {
		rawResult = body.Data
	}
	if len(rawResult) > 0 && string(rawResult) != "null" {
		if err := json.Unmarshal(rawResult, &input.Result); err != nil {
			return launchapp.ActionResultInput{}, httpx.InvalidRawJSONBodyError(err)
		}
	}
	if len(body.Data) > 0 && string(body.Data) != "null" {
		var probe map[string]json.RawMessage
		if err := json.Unmarshal(body.Data, &probe); err != nil {
			return launchapp.ActionResultInput{}, httpx.InvalidRawJSONBodyError(err)
		}
	}
	return input, nil
}
