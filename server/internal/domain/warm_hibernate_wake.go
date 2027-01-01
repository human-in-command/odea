package domain

import (
	"strings"
	"unicode"
)

type SleepingSession struct {
	SessionID   int64
	AgentID     int64
	AgentName   string
	MachineName string
	Code        string
	IsQuiet     bool
}

func MessageWakesHibernatedSession(humanAuthor bool, msg Message, who SleepingSession, replyParentSession *int64) bool {
	if msg.Kind == MessageKindSystem {
		return false
	}
	if humanAuthor {
		return true
	}
	hasExplicitReply := replyParentSession != nil && !msg.ReplyToDefaulted
	if hasExplicitReply && *replyParentSession == who.SessionID {
		return true
	}
	for _, rs := range msg.RequestStatuses {
		if rs.SessionID != nil {
			if *rs.SessionID == who.SessionID {
				return true
			}
			continue
		}
		if who.AgentID > 0 && rs.AgentID == who.AgentID {
			return true
		}
	}
	if MessageMentionsSession(msg.Content, who) {
		return true
	}
	return !hasExplicitReply && len(msg.RequestStatuses) == 0
}

func MessageMentionsSession(text string, who SleepingSession) bool {
	if strings.TrimSpace(who.AgentName) == "" {
		return false
	}
	candidates := []string{who.AgentName}
	if who.MachineName != "" {
		candidates = append(candidates, who.AgentName+"@"+who.MachineName)
	}
	if who.Code != "" {
		candidates = append(candidates, who.AgentName+"#"+who.Code)
		if who.MachineName != "" {
			candidates = append(candidates, who.AgentName+"@"+who.MachineName+"#"+who.Code)
		}
	}
	for _, token := range mentionTokens(text) {
		for _, c := range candidates {
			if token == c {
				return true
			}
		}
	}
	return false
}

func mentionTokens(text string) []string {
	var out []string
	runes := []rune(text)
	for i := 0; i < len(runes); i++ {
		if runes[i] != '@' {
			continue
		}
		if i > 0 && isMentionNameRune(runes[i-1]) {
			continue
		}
		j := i + 1
		j = scanMentionName(runes, j)
		if j < len(runes) && runes[j] == '@' {
			j = scanMentionName(runes, j+1)
		}
		if j < len(runes) && runes[j] == '#' {
			j = scanMentionName(runes, j+1)
		}
		token := strings.TrimRight(string(runes[i+1:j]), ".")
		if token != "" {
			out = append(out, token)
		}
		i = j - 1
	}
	return out
}

func scanMentionName(runes []rune, from int) int {
	j := from
	for j < len(runes) && isMentionNameRune(runes[j]) {
		j++
	}
	return j
}

func isMentionNameRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_' || r == '.'
}
