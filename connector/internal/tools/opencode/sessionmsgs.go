package opencode

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"odea/connector/internal/tools/turnspine"
)

// sessionMessage: a message of a session as the server lists it.
type sessionMessage struct {
	ID       string
	Role     string
	ParentID string
	Text     string
	// Done: an assistant message whose answer is complete.
	Done bool
}

// fetchMessages: `GET /session/{id}/message` — the last `limit` messages (0: all of them).
func fetchMessages(hc *http.Client, url, pw, sid string, limit int) ([]sessionMessage, error) {
	target := url + "/session/" + sid + "/message"
	if limit > 0 {
		target += "?limit=" + strconv.Itoa(limit)
	}
	req, err := http.NewRequest(http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	req.SetBasicAuth(serverUser, pw)
	resp, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("messages: %s", resp.Status)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return nil, err
	}
	return parseMessages(raw)
}

// errTruncated: the cap is reached before the first message handed — it will not change by asking again.
var errTruncated = errors.New("messages: the last ones read do not reach the first one handed")

// fetchSince: the messages of the session back to the first one handed to the turn (`floor`):
// the window grows (finalLimit, then 4× each time) until it reaches that id or the whole
// session. Past maxLimit the reading FAILS — a truncated listing is never taken for "not seen".
func fetchSince(hc *http.Client, url, pw, sid, floor string) ([]sessionMessage, error) {
	for limit := finalLimit; ; limit *= 4 {
		msgs, err := fetchMessages(hc, url, pw, sid, limit)
		if err != nil {
			return nil, err
		}
		if len(msgs) < limit || floor == "" || (len(msgs) > 0 && msgs[0].ID <= floor) {
			return msgs, nil
		}
		if limit*4 > maxLimit {
			return nil, errTruncated
		}
	}
}

// parseMessages (pure): the server's listing of a session.
func parseMessages(raw []byte) ([]sessionMessage, error) {
	var list []struct {
		Info struct {
			ID       string `json:"id"`
			Role     string `json:"role"`
			ParentID string `json:"parentID"`
			Time     struct {
				Completed *float64 `json:"completed"`
			} `json:"time"`
		} `json:"info"`
		Parts []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"parts"`
	}
	if err := json.Unmarshal(raw, &list); err != nil {
		return nil, err
	}
	out := make([]sessionMessage, 0, len(list))
	for _, m := range list {
		var text []string
		for _, p := range m.Parts {
			if p.Type == "text" && p.Text != "" {
				text = append(text, p.Text)
			}
		}
		out = append(out, sessionMessage{ID: m.Info.ID, Role: m.Info.Role, ParentID: m.Info.ParentID, Text: strings.Join(text, "\n"),
			Done: m.Info.Time.Completed != nil})
	}
	return out, nil
}

// answeredUsers (pure): the user messages a step of the model started after AND with them
// in view: the assistant's `parentID` is the last user message it saw when it began, so a
// message is answered once an assistant has a parent at or after it (ids ascend with time).
// A message posted after a step read the session, but before that step's assistant was
// created, has an id below the assistant's yet is NOT seen by it: its parent is earlier.
// (Two messages posted in one step share one answer.)
func answeredUsers(msgs []sessionMessage) []sessionMessage {
	var lastParent string
	for _, m := range msgs {
		if m.Role == "assistant" && m.ParentID > lastParent {
			lastParent = m.ParentID
		}
	}
	var out []sessionMessage
	for _, m := range msgs {
		if m.Role == "user" && lastParent >= m.ID {
			out = append(out, m)
		}
	}
	return out
}

// settled (pure): nothing is left for the server to do FOR THIS TURN — every message
// the turn handed (those with a hand marker) is answered, and the answers from the first
// of them on are complete. Older messages of the session, with or without an answer,
// are not waited for. No message handed: settled.
func settled(msgs []sessionMessage) bool {
	first := ""
	answered := map[string]bool{}
	for _, m := range answeredUsers(msgs) {
		answered[m.ID] = true
	}
	for _, m := range msgs {
		if m.Role != "user" || !ownHand(m) {
			continue
		}
		if first == "" {
			first = m.ID
		}
		if !answered[m.ID] {
			return false
		}
	}
	for _, m := range msgs {
		if first != "" && m.Role == "assistant" && m.ID > first && !m.Done {
			return false
		}
	}
	return true
}

// ownHand (pure): the message is one the connector handed over: its text opens with a hand
// marker AND its id is the one the connector computed for that hand (messageIDFor). A line
// in anyone's text can carry a marker, never the id the connector chose for a hand.
func ownHand(m sessionMessage) bool {
	if m.Role != "user" || !strings.HasPrefix(m.Text, "[odea-hand:") {
		return false
	}
	ms := turnspine.MarkersIn(m.Text)
	return len(ms) > 0 && m.ID == messageIDFor(ms[0].Hand)
}

type odeaEventPart struct {
	Text string `json:"text"`
}

type odeaEvent struct {
	Type      string        `json:"type"`
	SessionID string        `json:"sessionID"`
	Part      odeaEventPart `json:"part"`
}

// enteredLines (pure): the `odea_entered` lines written for the answered user messages
// that carry a hand marker.
func enteredLines(sid string, msgs []sessionMessage) []string {
	var lines []string
	for _, m := range answeredUsers(msgs) {
		if !ownHand(m) {
			continue
		}
		b, _ := json.Marshal(odeaEvent{Type: "odea_entered", SessionID: sid, Part: odeaEventPart{Text: m.Text}})
		lines = append(lines, string(b))
	}
	return lines
}

// lastNonHandUser (pure): the index of the last user message that is not one of the
// connector's hands — the turn's own starting prompt — -1 when the listing holds none.
func lastNonHandUser(msgs []sessionMessage) int {
	last := -1
	for i, m := range msgs {
		if m.Role == "user" && !ownHand(m) {
			last = i
		}
	}
	return last
}

// lastAssistantText (pure): the assistant text after the turn's starting user message
// (the last user message without an odea-hand steer marker).
// Returns "" when that user message has no assistant reply yet.
func lastAssistantText(msgs []sessionMessage) string {
	var out []string
	for _, m := range msgs[lastNonHandUser(msgs)+1:] {
		if m.Role == "assistant" {
			if s := strings.TrimSpace(m.Text); s != "" {
				out = append(out, s)
			}
		}
	}
	return strings.Join(out, "\n")
}

// completedAnswer (pure): the turn's answer is complete — no assistant message after the
// turn's starting user message is still running, and one of them carries text. The text
// read back is the join of those messages, so a message still streaming must not be read.
func completedAnswer(msgs []sessionMessage) bool {
	text := false
	for _, m := range msgs[lastNonHandUser(msgs)+1:] {
		if m.Role != "assistant" {
			continue
		}
		if !m.Done {
			return false
		}
		if strings.TrimSpace(m.Text) != "" {
			text = true
		}
	}
	return text
}

// odeaTextLine (pure): the `odea_text` line carrying a turn text read back from its server.
func odeaTextLine(sid, text string) string {
	b, _ := json.Marshal(odeaEvent{Type: "odea_text", SessionID: sid, Part: odeaEventPart{Text: text}})
	return string(b)
}
