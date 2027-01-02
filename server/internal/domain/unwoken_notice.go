package domain

import (
	"fmt"
	"slices"
	"strings"
)

const unwokenNoticeMax = 3

func UnwokenNotice(asleep []SleepingSession) string {
	if len(asleep) == 0 {
		return ""
	}
	var names []string
	for _, s := range asleep {
		if len(names) == unwokenNoticeMax {
			break
		}
		name := s.AgentName
		if s.MachineName != "" {
			name += "@" + s.MachineName
		}
		if s.Code != "" {
			name += "#" + s.Code
		}
		names = append(names, name)
	}
	list := strings.Join(names, ", ")
	if rest := len(asleep) - len(names); rest > 0 {
		list += fmt.Sprintf(" and %d others", rest)
	}
	byMention := ", or its exact mention"
	if slices.ContainsFunc(asleep, func(session SleepingSession) bool { return session.IsQuiet }) {
		byMention = ""
	}
	return "Asleep, not woken by this message: " + list +
		". Only if you need an answer from one: a request to it, a reply to one of its messages" + byMention + "."
}
