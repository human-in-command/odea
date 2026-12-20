package domain

import (
	"strings"
	"unicode"
)

// SleepingSession identifies a hibernated session the way a message can name
// it: its agent, its machine and its session code.
type SleepingSession struct {
	SessionID   int64
	AgentID     int64
	AgentName   string
	MachineName string
	Code        string
}

// MessageWakesHibernatedSession reports whether a message posted in a thread
// wakes a hibernated session. A human message always wakes it. An agent message
// wakes it only when it asks the session something: a request addressed to the
// session (or to its agent), a reply to one of its messages, or a mention of its
// exact identifier. A default reply target is not a reply the author chose, so
// it does not count.
func MessageWakesHibernatedSession(humanAuthor bool, msg Message, who SleepingSession, replyParentSession *int64) bool {
	if humanAuthor {
		return true
	}
	if replyParentSession != nil && !msg.ReplyToDefaulted && *replyParentSession == who.SessionID {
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
	return MessageMentionsSession(msg.Content, who)
}

// MessageMentionsSession reports whether a text mentions the session or its
// agent by an exact identifier: @agent, @agent@machine, @agent#code or
// @agent@machine#code. Each mention is a whole token after an "@" that is not
// glued to a preceding name; an identifier that differs in any part (another
// code, another machine, a longer agent name) does not match.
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

// mentionTokens returns the identifiers that follow each "@" of a text. An "@"
// starts a mention only when it does not follow a name character; the mention
// runs over name characters, one optional "@machine" part and one optional
// "#code" part, and trailing dots are sentence punctuation.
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
