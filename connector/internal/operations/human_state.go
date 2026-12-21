// The human's reading state: what agents read of their list in `agora
// documents`, `odea document` and the review decks.
package operations

import (
	"strings"

	"odea/shared/apiv3"
)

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
func humanState(e apiv3.DocumentHumanState) string {
	switch e.State {
	case apiv3.HumanReadStateNew:
		return "new"
	case apiv3.HumanReadStateOpen:
		return "opened " + when(derefStr(e.OpenedAt))
	case "modified":
		return "modified since visit"
	case apiv3.HumanReadStateFiled:
		switch derefStr(e.Comment) {
		case "read":
			return "read " + when(derefStr(e.FiledAt))
		case "unopened":
			return "filed unopened " + when(derefStr(e.FiledAt))
		case "decided":
			return "decided " + when(derefStr(e.FiledAt))
		case "automatic":
			if openedAt := derefStr(e.OpenedAt); openedAt != "" {
				return "auto-filed (opened " + when(openedAt) + ")"
			}
			return "auto-filed, unopened"
		}
		return "filed"
	}
	return ""
}

// humanStateMark: "· read on 30/10 14:12" at the end of a line; nothing
// without a state.
func humanStateMark(hs *apiv3.DocumentHumanState) string {
	if hs == nil {
		return ""
	}
	if t := humanState(*hs); t != "" {
		return " · " + t
	}
	return ""
}
