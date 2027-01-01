package launch

import (
	"encoding/json"
	"strings"

	"odea/server/internal/adapters/httpapi/httpx"
	launchapp "odea/server/internal/app/launch"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type LaunchResultJSON = httpx.LaunchResultJSON

// LevelFallbackJSON is present when the requested level could not be served.
type LevelFallbackJSON = httpx.LevelFallbackJSON

func decodeJSONObjectMap(raw json.RawMessage) (map[string]json.RawMessage, bool) {
	if len(raw) == 0 {
		return nil, false
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil || m == nil {
		return nil, false
	}
	return m, true
}

func rawMapString(m map[string]json.RawMessage, key string) string {
	var s string
	if raw, ok := m[key]; ok {
		_ = json.Unmarshal(raw, &s)
	}
	return s
}

func rawMapFloat64(m map[string]json.RawMessage, key string) (float64, bool) {
	var f float64
	if raw, ok := m[key]; ok && json.Unmarshal(raw, &f) == nil {
		return f, true
	}
	return 0, false
}

func rawMapBool(m map[string]json.RawMessage, key string) bool {
	var b bool
	if raw, ok := m[key]; ok {
		_ = json.Unmarshal(raw, &b)
	}
	return b
}

func setRawMapString(m map[string]json.RawMessage, key, value string) {
	b, _ := json.Marshal(value)
	m[key] = b
}

func copyLaunchAccountMeta(out *LaunchResultJSON, actObj *apiv3.Action) {
	if out == nil || actObj == nil {
		return
	}
	params, ok := decodeJSONObjectMap(actObj.Parameters)
	if !ok {
		return
	}
	if p := rawMapString(params, "provider"); strings.TrimSpace(p) != "" {
		provider := strings.TrimSpace(p)
		out.Provider = &provider
	}
	if l := rawMapString(params, "account_label"); strings.TrimSpace(l) != "" {
		label := strings.TrimSpace(l)
		out.AccountLabel = &label
	}
}

func LaunchResultToJSON(res launchapp.LaunchSessionResult) LaunchResultJSON {
	actObj := httpx.ActionToJSON(res.Action)
	if res.ThreadID > 0 {
		tid := res.ThreadID
		actObj.ThreadID = &tid
	}
	if res.BriefMessageID != nil {
		actObj.BriefMessageID = res.BriefMessageID
	}
	if res.ChosenTool != "" {
		tool := res.ChosenTool
		actObj.Tool = &tool
	}
	if len(res.AttachedDocs) > 0 {
		actObj.AttachedDocs = res.AttachedDocs
	}
	if res.TaskContract != nil {
		actObj.TaskContract = res.TaskContract
	}
	out := LaunchResultJSON{
		ID:       res.Action.ID,
		State:    domain.ActionState(res.Action.State),
		Action:   actObj,
		ActionID: res.Action.ID,
		Tool:     res.ChosenTool,
		Model:    res.ChosenModel,
		Rank:     res.Rank,
	}
	if res.ThreadID > 0 {
		tid := res.ThreadID
		out.ThreadID = &tid
	}
	if res.BriefMessageID != nil {
		out.BriefMessageID = res.BriefMessageID
	}
	if len(res.AttachedDocs) > 0 {
		out.AttachedDocs = res.AttachedDocs
	}
	if res.ChosenEffort != "" {
		effort := res.ChosenEffort
		out.Effort = &effort
	}
	if res.LevelFallback != nil {
		fb := httpx.LevelFallbackToJSON(res.LevelFallback)
		out.LevelFallback = &fb
	}
	copyLaunchAccountMeta(&out, &actObj)
	if res.TaskContract != nil {
		out.TaskContract = res.TaskContract
	}
	if res.Warning != "" {
		warning := res.Warning
		out.Warning = &warning
	}
	if res.Seat != nil {
		out.Seat = &apiv3.LaunchSeat{Held: string(res.Seat.Seat), CountsFor: string(res.Seat.Counted()), LevelUnknown: res.Seat.LevelUnknown}
	}
	return out
}
