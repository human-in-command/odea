package ui

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/shared/apiv3"
)

const (
	browseDefaultWait = 8 * time.Second
	browseMaxWaitMS   = 15000
	browsePollEvery   = 50 * time.Millisecond
)

// machineBrowseRequest is the body of a folder browse call.
type machineBrowseRequest struct {
	Machine string  `json:"machine"`
	Tool    string  `json:"tool"`
	Path    *string `json:"path"`
	Reread  bool    `json:"reread"`
	WaitMS  int     `json:"wait_ms"`
}

// MachineBrowseResponse is a folder listing. The listing fields (path, parent,
// root, entries, truncated, to_approve, repository) are what the host sent,
// passed through as received. Fields follow the sorted JSON names, the order
// the former map encoder used.
type MachineBrowseResponse struct {
	ActionID   int64           `json:"action_id"`
	Entries    json.RawMessage `json:"entries"`
	Machine    string          `json:"machine"`
	Parent     json.RawMessage `json:"parent"`
	Path       json.RawMessage `json:"path"`
	Repository json.RawMessage `json:"repository"`
	Root       json.RawMessage `json:"root"`
	Roots      []string        `json:"roots"`
	ToApprove  json.RawMessage `json:"to_approve"`
	Tool       string          `json:"tool"`
	Truncated  json.RawMessage `json:"truncated"`
}

// browseParams are the parameters the connector receives for a browse action.
type browseParams struct {
	Machine string  `json:"machine"`
	Path    *string `json:"path"`
	Reread  bool    `json:"reread"`
	Tool    string  `json:"tool"`
}

// browseTarget is the machine and installation a browse runs on.
type browseTarget struct {
	machineID int64
	roots     []string
	instID    int64
	instTool  string
}

// HandleUIMachinesBrowse handles remote machine directory browsing from the web UI.
func (h *Handler) HandleUIMachinesBrowse(w http.ResponseWriter, r *http.Request) {
	actor, err := h.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if h.deps.UI == nil {
		httpx.WriteError(w, r, h.deps.Logger, fmt.Errorf("database pool not configured"))
		return
	}
	var body machineBrowseRequest
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	machineName := strings.TrimSpace(body.Machine)
	if machineName == "" {
		httpx.WriteError(w, r, h.deps.Logger, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"Machine name is required.",
			"Specify the target machine name.",
			apiv3.FieldProblem{Name: "machine", Problem: "is required"},
		))
		return
	}
	target, err := h.loadBrowseTarget(r.Context(), actor, machineName, strings.TrimSpace(body.Tool))
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	actionID, err := h.requestBrowseAction(r.Context(), actor, body, machineName, target)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	state, resultRaw, cancelled, err := h.awaitBrowseAction(r.Context(), actionID, browseWait(body.WaitMS))
	if cancelled {
		return
	}
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	resMap, err := h.settleBrowseResult(r.Context(), state, resultRaw, actionID, machineName)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	entries := RawEntriesOrEmpty(resMap["entries"])
	httpx.WriteJSON(w, http.StatusOK, MachineBrowseResponse{
		ActionID:   actionID,
		Entries:    entries,
		Machine:    machineName,
		Parent:     RawOrDefault(resMap["parent"], json.RawMessage("null")),
		Path:       RawOrDefault(resMap["path"], json.RawMessage("null")),
		Repository: RawOrDefault(resMap["repository"], json.RawMessage("null")),
		Root:       RawOrDefault(resMap["root"], json.RawMessage("null")),
		Roots:      target.roots,
		ToApprove:  RawOrDefault(resMap["to_approve"], json.RawMessage("null")),
		Tool:       target.instTool,
		Truncated:  RawOrDefault(resMap["truncated"], json.RawMessage("null")),
	})
}

// loadBrowseTarget finds the caller's machine by name and its installation,
// the one of the wanted tool or else the first.
func (h *Handler) loadBrowseTarget(ctx context.Context, actor domain.Actor, machineName, toolName string) (browseTarget, error) {
	found, err := h.deps.UI.FindBrowseTarget(ctx, actor, machineName, toolName)
	if err != nil {
		return browseTarget{}, err
	}
	return browseTarget{
		machineID: found.Machine.ID,
		roots:     ExtractDeclaredRoots(found.Machine.CapabilitiesRaw),
		instID:    found.Installation.ID,
		instTool:  found.Installation.Tool,
	}, nil
}

// RawEntriesOrEmpty normalizes absent or null JSON entries to an empty array.
func RawEntriesOrEmpty(v json.RawMessage) json.RawMessage {
	trimmed := bytes.TrimSpace(v)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return json.RawMessage("[]")
	}
	return v
}

// RawOrDefault returns v when non-empty, or fallback otherwise.
func RawOrDefault(v, fallback json.RawMessage) json.RawMessage {
	if len(v) == 0 {
		return fallback
	}
	return v
}

// ExtractDeclaredRoots reads declared browse roots from machine capabilities JSON.
func ExtractDeclaredRoots(capsRaw []byte) []string {
	if len(capsRaw) == 0 {
		return []string{}
	}
	var caps map[string]json.RawMessage
	if err := json.Unmarshal(capsRaw, &caps); err != nil {
		return []string{}
	}
	for _, key := range []string{"roots", "racines"} {
		raw, ok := caps[key]
		if !ok {
			continue
		}
		var arr []json.RawMessage
		if err := json.Unmarshal(raw, &arr); err != nil || arr == nil {
			continue
		}
		out := make([]string, 0, len(arr))
		for _, item := range arr {
			var s string
			if err := json.Unmarshal(item, &s); err == nil && strings.TrimSpace(s) != "" {
				out = append(out, strings.TrimSpace(s))
			}
		}
		return out
	}
	return []string{}
}

// requestBrowseAction records the browse action and wakes the machine's
// connector at once when an event bus is attached.
func (h *Handler) requestBrowseAction(ctx context.Context, actor domain.Actor, body machineBrowseRequest, machineName string, t browseTarget) (int64, error) {
	params := browseParams{Machine: machineName, Reread: body.Reread, Tool: t.instTool}
	if body.Path != nil && strings.TrimSpace(*body.Path) != "" {
		p := strings.TrimSpace(*body.Path)
		params.Path = &p
	}
	paramsBytes, err := json.Marshal(params)
	if err != nil {
		return 0, fmt.Errorf("marshal browse params: %w", err)
	}
	now := h.deps.Clock.Now().UTC()
	reqHandle := actor.UserLogin
	if reqHandle == "" {
		reqHandle = "operator"
	}
	actionID, err := h.deps.UI.CreateBrowseAction(ctx, t.instID, reqHandle, paramsBytes, now)
	if err != nil {
		return 0, err
	}
	h.wakeBrowseConnector(ctx, actionID, t.machineID, now)
	return actionID, nil
}

type browseWakeup struct {
	ActionID  int64  `json:"action_id"`
	MachineID int64  `json:"machine_id"`
	Type      string `json:"type"`
}

func (h *Handler) wakeBrowseConnector(ctx context.Context, actionID, machineID int64, now time.Time) {
	if h.deps.EventBus == nil {
		return
	}
	rawEv, err := json.Marshal(browseWakeup{ActionID: actionID, MachineID: machineID, Type: domain.ActionTypeHostFSBrowse})
	if err != nil {
		return
	}
	ev := ports.Event{Type: "action.requested", Payload: rawEv, OccurredAt: now}
	_ = h.deps.EventBus.Publish(ctx, fmt.Sprintf("actions_machine_%d", machineID), ev)
	_ = h.deps.EventBus.Publish(ctx, fmt.Sprintf("connector_machine_%d", machineID), ev)
}

func browseWait(waitMS int) time.Duration {
	if waitMS > 0 && waitMS <= browseMaxWaitMS {
		return time.Duration(waitMS) * time.Millisecond
	}
	return browseDefaultWait
}

// awaitBrowseAction polls the action until the host settles it or the wait
// ends. It reports cancelled when the request went away while waiting.
func (h *Handler) awaitBrowseAction(ctx context.Context, actionID int64, wait time.Duration) (state string, resultRaw []byte, cancelled bool, err error) {
	deadline := time.Now().Add(wait)
	for {
		var err error
		state, resultRaw, err = h.deps.UI.GetBrowseActionState(ctx, actionID)
		if err != nil {
			return "", nil, false, err
		}
		if (state != domain.ActionStateRequested && state != domain.ActionStateInProgress) || time.Now().After(deadline) {
			return state, resultRaw, false, nil
		}
		select {
		case <-ctx.Done():
			return "", nil, true, nil
		case <-time.After(browsePollEvery):
		}
	}
}

// settleBrowseResult turns the final action state into the host's listing, a
// timeout (after cancelling a request nobody took) or a refusal.
func (h *Handler) settleBrowseResult(ctx context.Context, state string, resultRaw []byte, actionID int64, machineName string) (map[string]json.RawMessage, error) {
	if state == domain.ActionStateRequested {
		cancelRes, _ := json.Marshal(struct {
			Detail string `json:"detail"`
		}{Detail: "host did not respond in time"})
		_ = h.deps.UI.CancelRequestedBrowseAction(ctx, actionID, cancelRes, h.deps.Clock.Now().UTC())
	}
	if state == domain.ActionStateRequested || state == domain.ActionStateInProgress {
		return nil, domain.NewRefusal(
			http.StatusGatewayTimeout,
			apiv3.RefusalCode("slow_host"),
			fmt.Sprintf("The host service on %s did not return the directory listing in time.", machineName),
			"Verify that the connector is running and retry.",
		)
	}
	var resMap map[string]json.RawMessage
	if len(resultRaw) > 0 {
		_ = json.Unmarshal(resultRaw, &resMap)
	}
	if resMap == nil {
		resMap = map[string]json.RawMessage{}
	}
	if state != domain.ActionStateDone {
		var detail string
		for _, k := range []string{"detail", "error"} {
			if raw := resMap[k]; len(raw) > 0 {
				var s string
				if json.Unmarshal(raw, &s) == nil && s != "" {
					detail = s
					break
				}
			}
		}
		if detail == "" {
			detail = state
		}
		return nil, domain.InvalidInput(
			apiv3.RefusalCode("browse_refused"),
			fmt.Sprintf("Host refused directory browse: %s.", detail),
			"Choose a folder under an allowed root.",
		)
	}
	return resMap, nil
}
