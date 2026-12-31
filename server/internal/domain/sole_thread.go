package domain

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

const subjectEllipsis = "…"

type SoleThreadParticipant struct {
	AgentID        int64
	AgentType      string
	SessionID      *int64
	SessionEndedAt *time.Time
}

func SessionAloneInThread(participants []SoleThreadParticipant, agentID, sessionID int64) bool {
	if len(participants) == 0 {
		return false
	}
	for _, p := range participants {
		if p.AgentID != agentID || p.SessionID == nil || *p.SessionID != sessionID {
			return false
		}
	}
	return true
}

func RemainingAloneParticipant(participants []SoleThreadParticipant) *SoleThreadParticipant {
	if len(participants) != 1 {
		return nil
	}
	p := participants[0]
	if IsHumanAgentType(p.AgentType) || p.SessionID == nil || p.SessionEndedAt != nil {
		return nil
	}
	cp := p
	return &cp
}

func FormatThreadBreadcrumbLine(before string, threadID int64, subject, after string) string {
	head := before + " \""
	tail := fmt.Sprintf("\" (thread #%d)%s", threadID, after)
	room := BreadcrumbLineMax - utf8.RuneCountInString(head) - utf8.RuneCountInString(tail)
	cleanSubj := strings.Join(strings.Fields(subject), " ")
	if room <= 0 {
		cleanSubj = ""
	} else if utf8.RuneCountInString(cleanSubj) > room {
		runes := []rune(cleanSubj)
		if room > 1 {
			cleanSubj = string(runes[:room-1]) + subjectEllipsis
		} else {
			cleanSubj = subjectEllipsis
		}
	}
	out := head + cleanSubj + tail
	if utf8.RuneCountInString(out) > BreadcrumbLineMax {
		out = string([]rune(out)[:BreadcrumbLineMax])
	}
	return out
}

func SoleThreadLine(threadID int64, subject string) string {
	return FormatThreadBreadcrumbLine(
		"Only you left in thread",
		threadID,
		subject,
		fmt.Sprintf(": close it if it has no further purpose (odea close %d), otherwise keep it", threadID),
	)
}
