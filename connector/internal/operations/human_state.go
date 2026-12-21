// The human's reading state: what agents read of their list in `agora
// documents`, `odea document` and the review decks.
package operations

import (
	"encoding/json"
	"strings"

	"odea/connector/internal/pyjson"
)

type humanStateDetail struct {
	State    jsonStr `json:"state"`
	Comment  jsonStr `json:"comment"`
	OpenedAt jsonStr `json:"opened_at"`
	FiledAt  jsonStr `json:"filed_at"`
}

type humanStateEnvelope struct {
	HumanState jsonObj[humanStateDetail] `json:"human_state"`
}

// when: "on 30/10 14:12", or "at 14:12" today (HM).
func when(iso string) string {
	h := HM(iso)
	if strings.Contains(h, "/") {
		return "on " + h
	}
	return "at " + h
}

// humanState: "new", "opened on …", "modified since visit", "read on …"
// (opened then filed: not necessarily read to the end), "filed unopened on
// …", "decided on …", "auto-filed"; empty without `human_state` (no human in
// the thread, or an older server).
func humanState(e humanStateDetail) string {
	switch e.State.Val {
	case "new":
		return "new"
	case "open":
		return "opened " + when(e.OpenedAt.Val)
	case "modified":
		return "modified since visit"
	case "filed":
		switch e.Comment.Val {
		case "read":
			return "read " + when(e.FiledAt.Val)
		case "unopened":
			return "filed unopened " + when(e.FiledAt.Val)
		case "decided":
			return "decided " + when(e.FiledAt.Val)
		case "automatic":
			if e.OpenedAt.Val != "" {
				return "auto-filed (opened " + when(e.OpenedAt.Val) + ")"
			}
			return "auto-filed, unopened"
		}
		return "filed"
	}
	return ""
}

// humanStateMark: "· read on 30/10 14:12" at the end of a line; nothing
// without a state.
func humanStateMark(d *pyjson.Object) string {
	if d == nil {
		return ""
	}
	b, err := json.Marshal(d)
	if err != nil {
		return ""
	}
	var env humanStateEnvelope
	if err := json.Unmarshal(b, &env); err != nil || !env.HumanState.Set {
		return ""
	}
	if t := humanState(env.HumanState.Val); t != "" {
		return " · " + t
	}
	return ""
}
