package runtime

import (
	"net/http"
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	runtimeapp "odea/server/internal/app/runtime"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (h *handler) handleConnectorReconnect(w http.ResponseWriter, r *http.Request) {
	actor, ok := httpx.RequireConnectorMachine(w, r, h.deps.Logger)
	if !ok {
		return
	}
	waitDur, err := httpx.ParseWaitSeconds(r.URL.Query().Get("wait"), 0)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if waitDur > 25*time.Second {
		waitDur = 25 * time.Second
	}
	_ = httpx.DisableWriteDeadline(w)

	known := strings.TrimSpace(r.URL.Query().Get("known"))
	flow, err := h.deps.Runtime.WaitConnectorReconnect(r.Context(), actor, known, waitDur)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if flow == nil {
		httpx.WriteJSON(w, http.StatusOK, apiv3.ReconnectFlowResponse{Flow: nil})
		return
	}
	stream := ReconnectStreamToJSON(*flow)
	httpx.WriteJSON(w, http.StatusOK, apiv3.ReconnectFlowResponse{Flow: &stream})
}

func (h *handler) handleConnectorReconnectStep(w http.ResponseWriter, r *http.Request) {
	actor, ok := httpx.RequireConnectorMachine(w, r, h.deps.Logger)
	if !ok {
		return
	}
	streamID := strings.TrimSpace(r.PathValue("id"))
	var body reconnectStepBody
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	updated, err := h.deps.Runtime.ReportConnectorReconnectStep(r.Context(), actor, streamID, runtimeapp.ReconnectStepInput{
		Step:         body.Step,
		URL:          body.URL,
		UserCode:     body.UserCode,
		AwaitingCode: body.AwaitingCode,
		Message:      body.Message,
	})
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, apiv3.ReconnectStepResponse{
		OK:   true,
		Flow: ReconnectStreamToJSON(updated),
	})
}

func (h *handler) handleStartReconnect(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	var body startReconnectBody
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	created, err := h.deps.Runtime.StartReconnectStream(r.Context(), actor, body.MachineID, body.ID, body.Tool)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	flow := ReconnectStreamToJSON(created)
	httpx.WriteJSON(w, http.StatusCreated, apiv3.ReconnectFlowResponse{Flow: &flow})
}

func ReconnectStreamToJSON(rs domain.ReconnectStream) apiv3.ReconnectStream {
	return apiv3.ReconnectStream{
		ID:           rs.ID,
		MachineID:    rs.MachineID,
		Tool:         rs.Tool,
		Step:         apiv3.ReconnectStep(rs.Step),
		URL:          httpx.NullableStrPtr(rs.URL),
		UserCode:     httpx.NullableStrPtr(rs.UserCode),
		AwaitingCode: rs.AwaitingCode,
		Code:         httpx.NullableStrPtr(rs.Code),
		Message:      httpx.NullableStrPtr(rs.Message),
		CreatedAt:    rs.CreatedAt.UTC().Format(time.RFC3339Nano),
		UpdatedAt:    rs.UpdatedAt.UTC().Format(time.RFC3339Nano),
		FinishedAt:   httpx.NullableTimeStr(rs.FinishedAt),
	}
}
