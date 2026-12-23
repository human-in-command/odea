package ui

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
	"odea/shared/apiv3"
)

func uiPermissionRowFromPort(row uiports.ThreadPermissionRow) PermissionRow {
	return PermissionRow{
		ID:             row.ID,
		RequestID:      row.RequestID,
		SessionID:      row.SessionID,
		Kind:           row.Kind,
		Tool:           row.Tool,
		InputRaw:       row.InputRaw,
		InputTruncated: row.InputTruncated,
		InputSHA256:    row.InputSHA256,
		OptionsRaw:     row.OptionsRaw,
		State:          row.State,
		Since:          row.Since,
		ExpiresOn:      row.ExpiresOn,
		CreatedAt:      row.CreatedAt,
		SessionCode:    row.SessionCode,
		SessionRole:    row.SessionRole,
		Handle:         row.Handle,
		AgentType:      row.AgentType,
		Repo:           row.Repo,
		Machine:        row.Machine,
	}
}

type threadPermissionsJSON struct {
	ThreadID int64                  `json:"thread_id"`
	Items    []httpx.PermissionCard `json:"items"`
}

type reconnectStartedJSON struct {
	ID           string  `json:"id"`
	Tool         string  `json:"tool"`
	Step         string  `json:"step"`
	URL          *string `json:"url"`
	UserCode     *string `json:"user_code"`
	AwaitingCode bool    `json:"awaiting_code"`
	Message      *string `json:"message"`
	ExpiresAt    string  `json:"expires_at"`
	ExpiresOn    string  `json:"expires_on"`
}

type reconnectViewJSON struct {
	ID           string  `json:"id"`
	Tool         string  `json:"tool"`
	Step         string  `json:"step"`
	URL          *string `json:"url"`
	UserCode     *string `json:"user_code"`
	AwaitingCode bool    `json:"awaiting_code"`
	Message      *string `json:"message"`
	ExpiresAt    string  `json:"expires_at"`
}

type reconnectPasteJSON struct {
	ID           string  `json:"id"`
	Tool         string  `json:"tool"`
	Step         string  `json:"step"`
	URL          *string `json:"url"`
	UserCode     *string `json:"user_code"`
	AwaitingCode bool    `json:"awaiting_code"`
	Message      *string `json:"message"`
}

type reconnectCancelJSON struct {
	ID           string  `json:"id"`
	Tool         string  `json:"tool"`
	Step         string  `json:"step"`
	AwaitingCode bool    `json:"awaiting_code"`
	Message      *string `json:"message"`
}

// CompactRequestJSON is the response of POST /api/v3/ui/sessions/{session_id}/compact.
type CompactRequestJSON struct {
	ID          int64              `json:"id"`
	Type        string             `json:"type"`
	State       domain.ActionState `json:"state"`
	SessionID   int64              `json:"session_id"`
	Lane        *string            `json:"lane"`
	Reason      *string            `json:"reason"`
	HumanLine   *string            `json:"human_line"`
	Percentage  *int               `json:"percentage"`
	RequestedAt string             `json:"requested_at"`
	FinishedAt  *string            `json:"finished_at"`
	Result      *string            `json:"result"`
}

func (h *Handler) handleUIThreadPermissions(w http.ResponseWriter, r *http.Request) {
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
	if _, err := h.LoadVisibleThread(r.Context(), actor.UserID, threadID); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	items := make([]httpx.PermissionCard, 0)
	inThread := map[int64]struct{}{}
	if h.deps.DBReady {
		if !h.EnsureUIService(w, r) {
			return
		}
		rows, threadSessions, err := h.deps.UI.ListThreadPermissionsSnapshot(r.Context(), actor, threadID)
		if err != nil {
			httpx.WriteError(w, r, h.deps.Logger, err)
			return
		}
		for _, row := range rows {
			items = append(items, httpx.NewPermissionRequestCard(BuildUIPermissionCard(uiPermissionRowFromPort(row))))
		}
		inThread = threadSessions
	}
	// Priority per session: open request > wait card > raw activity.
	now := h.deps.Clock.Now().UTC()
	var waitCards, activityCards []httpx.PermissionCard
	for _, c := range h.LoadOpenPermissionWaitCards(r.Context(), actor.UserID) {
		waitCards = append(waitCards, httpx.NewPermissionWaitCard(BuildPermissionWaitCard(c, "action")))
	}
	for _, c := range h.LoadThreadActivityPermissionWaits(r.Context(), actor.UserID, threadID, now) {
		activityCards = append(activityCards, httpx.NewPermissionWaitCard(BuildPermissionWaitCard(c, "activity")))
	}
	items = MergeThreadPermissionWaits(items, waitCards, activityCards, inThread)
	httpx.WriteJSON(w, http.StatusOK, threadPermissionsJSON{
		ThreadID: threadID,
		Items:    items,
	})
}

// parseReconnectCard parses the reconnect "card" field, accepting either an
// integer card ID or a composite "<machine_id>:<tool>" string emitted by For You.
func parseReconnectCard(raw json.RawMessage) (cardID int64, machineID *int64, tool string, err error) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return 0, nil, "", nil
	}
	var num int64
	if err := json.Unmarshal(raw, &num); err == nil {
		if num < 0 {
			return 0, nil, "", domain.InvalidInput(apiv3.CodeInvalidField, "Field 'card' must be a non-negative integer or '<machine_id>:<tool>'.", "Provide a valid disconnection card identifier.")
		}
		return num, nil, "", nil
	}
	var str string
	if err := json.Unmarshal(raw, &str); err != nil {
		return 0, nil, "", domain.InvalidInput(apiv3.CodeInvalidField, "Field 'card' must be an integer or '<machine_id>:<tool>' string.", "Provide a valid disconnection card identifier.")
	}
	str = strings.TrimSpace(str)
	if str == "" {
		return 0, nil, "", nil
	}
	if idx := strings.IndexByte(str, ':'); idx >= 0 {
		machPart := strings.TrimSpace(str[:idx])
		toolPart := strings.TrimSpace(str[idx+1:])
		mid, parseErr := strconv.ParseInt(machPart, 10, 64)
		if parseErr != nil || mid <= 0 || toolPart == "" {
			return 0, nil, "", domain.InvalidInput(apiv3.CodeInvalidField, "Field 'card' must match '<machine_id>:<tool>'.", "Provide a valid disconnection card identifier.")
		}
		return 0, &mid, toolPart, nil
	}
	if parsed, parseErr := strconv.ParseInt(str, 10, 64); parseErr == nil && parsed >= 0 {
		return parsed, nil, "", nil
	}
	return 0, nil, "", domain.InvalidInput(apiv3.CodeInvalidField, "Field 'card' must be an integer or '<machine_id>:<tool>' string.", "Provide a valid disconnection card identifier.")
}

func (h *Handler) handleUIStartReconnect(w http.ResponseWriter, r *http.Request) {
	actor, err := h.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body struct {
		Card      json.RawMessage `json:"card"`
		MachineID *int64          `json:"machine_id"`
		Tool      string          `json:"tool"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	cardID, cardMachID, cardTool, err := parseReconnectCard(body.Card)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	machineID := body.MachineID
	if machineID == nil && cardMachID != nil {
		machineID = cardMachID
	}
	tool := strings.TrimSpace(body.Tool)
	if tool == "" && cardTool != "" {
		tool = cardTool
	}
	if !h.EnsureUIService(w, r) {
		return
	}
	res, err := h.deps.UI.StartReconnect(r.Context(), actor, machineID, cardID, tool)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if machineID != nil && h.deps.PublishReconnectWake != nil {
		h.deps.PublishReconnectWake(r.Context(), *machineID, domain.LiveReconnectRequested{ID: res.ID, Step: res.Step, Tool: res.Tool})
	}
	expStr := res.ExpiresAt.Format(time.RFC3339Nano)
	httpx.WriteJSON(w, http.StatusOK, reconnectStartedJSON{
		ID:           res.ID,
		Tool:         res.Tool,
		Step:         res.Step,
		URL:          nil,
		UserCode:     nil,
		AwaitingCode: false,
		Message:      nil,
		ExpiresAt:    expStr,
		ExpiresOn:    expStr,
	})
}

func (h *Handler) handleUIGetReconnect(w http.ResponseWriter, r *http.Request) {
	actor, err := h.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	streamID := strings.TrimSpace(r.PathValue("stream_id"))
	if !h.EnsureUIService(w, r) {
		return
	}
	view, err := h.deps.UI.GetReconnect(r.Context(), actor, streamID)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, reconnectViewJSON{
		ID:           view.ID,
		Tool:         view.Tool,
		Step:         view.Step,
		URL:          view.URL,
		UserCode:     view.UserCode,
		AwaitingCode: view.AwaitingCode,
		Message:      view.Message,
		ExpiresAt:    view.ExpiresAt.UTC().Format(time.RFC3339Nano),
	})
}

func (h *Handler) handleUIPasteReconnectCode(w http.ResponseWriter, r *http.Request) {
	actor, err := h.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	streamID := strings.TrimSpace(r.PathValue("stream_id"))
	var body struct {
		Code string `json:"code"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if !h.EnsureUIService(w, r) {
		return
	}
	if err := h.deps.UI.EnsureReconnectTable(r.Context()); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if h.deps.PasteReconnectCode == nil {
		httpx.WriteError(w, r, h.deps.Logger, errors.New("orchestration service is unavailable"))
		return
	}
	updated, err := h.deps.PasteReconnectCode(r.Context(), actor, streamID, body.Code)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, reconnectPasteJSON{
		ID:           updated.ID,
		Tool:         updated.Tool,
		Step:         updated.Step,
		URL:          httpx.NullableStrPtr(updated.URL),
		UserCode:     httpx.NullableStrPtr(updated.UserCode),
		AwaitingCode: updated.AwaitingCode,
		Message:      httpx.NullableStrPtr(updated.Message),
	})
}

func (h *Handler) handleUICancelReconnect(w http.ResponseWriter, r *http.Request) {
	actor, err := h.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	streamID := strings.TrimSpace(r.PathValue("stream_id"))
	if !h.EnsureUIService(w, r) {
		return
	}
	if err := h.deps.UI.EnsureReconnectTable(r.Context()); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if h.deps.CancelReconnectStream == nil {
		httpx.WriteError(w, r, h.deps.Logger, errors.New("orchestration service is unavailable"))
		return
	}
	updated, err := h.deps.CancelReconnectStream(r.Context(), actor, streamID)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, reconnectCancelJSON{
		ID:           updated.ID,
		Tool:         updated.Tool,
		Step:         updated.Step,
		AwaitingCode: updated.AwaitingCode,
		Message:      httpx.NullableStrPtr(updated.Message),
	})
}

func (h *Handler) handleUIRequestCompact(w http.ResponseWriter, r *http.Request) {
	actor, err := h.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	sessionID, err := strconv.ParseInt(r.PathValue("session_id"), 10, 64)
	if err != nil || sessionID <= 0 {
		httpx.WriteError(w, r, h.deps.Logger, domain.InvalidInput(apiv3.CodeInvalidField, "Invalid session_id.", "Pass a numeric session ID."))
		return
	}
	var body struct {
		ThreadID *int64 `json:"thread_id"`
		Reason   string `json:"reason"`
	}
	if r.Body != nil {
		if err := httpx.DecodeOptionalJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
			httpx.WriteError(w, r, h.deps.Logger, err)
			return
		}
	}
	if !h.EnsureUIService(w, r) {
		return
	}
	res, err := h.deps.UI.RequestSessionCompact(r.Context(), actor, sessionID, body.ThreadID, body.Reason)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	status := http.StatusOK
	if res.Created {
		status = http.StatusCreated
	}
	httpx.WriteJSON(w, status, CompactRequestJSON{
		ID:          res.ID,
		Type:        res.Type,
		State:       domain.ActionState(res.State),
		SessionID:   res.SessionID,
		Lane:        res.Lane,
		Reason:      res.Reason,
		HumanLine:   res.HumanLine,
		Percentage:  res.Percentage,
		RequestedAt: res.RequestedAt.Format(time.RFC3339Nano),
		FinishedAt:  nil,
		Result:      nil,
	})
}
