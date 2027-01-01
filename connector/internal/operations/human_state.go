package operations

import (
	"strings"
	"time"

	"odea/shared/apiv3"
)

func when(iso string, loc *time.Location) string {
	h := HM(iso, loc)
	if strings.Contains(h, "/") {
		return "on " + h
	}
	return "at " + h
}

// "read on" means opened then filed, not necessarily read to the end.
func humanState(e apiv3.DocumentHumanState, loc *time.Location) string {
	switch e.State {
	case apiv3.HumanReadStateNew:
		return "new"
	case apiv3.HumanReadStateOpen:
		return "opened " + when(derefStr(e.OpenedAt), loc)
	case "modified":
		return "modified since visit"
	case apiv3.HumanReadStateFiled:
		switch derefStr(e.Comment) {
		case "read":
			return "read " + when(derefStr(e.FiledAt), loc)
		case "unopened":
			return "filed unopened " + when(derefStr(e.FiledAt), loc)
		case "decided":
			return "decided " + when(derefStr(e.FiledAt), loc)
		case "automatic":
			if openedAt := derefStr(e.OpenedAt); openedAt != "" {
				return "auto-filed (opened " + when(openedAt, loc) + ")"
			}
			return "auto-filed, unopened"
		}
		return "filed"
	}
	return ""
}

func humanStateMark(hs *apiv3.DocumentHumanState, loc *time.Location) string {
	if hs == nil {
		return ""
	}
	if t := humanState(*hs, loc); t != "" {
		return " · " + t
	}
	return ""
}
