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

type sessionMessage struct {
	ID       string
	Role     string
	ParentID string
	Text     string
	Done     bool
}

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

// The cap is reached before the first message handed: asking again will not change it.
var errTruncated = errors.New("messages: the last ones read do not reach the first one handed")

// Past maxLimit the reading fails: a truncated listing is never taken for "not seen".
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

// A message is answered once an assistant has a parentID at or after it: the
// parent is the last user message the step saw (ids ascend with time). A message
// posted after that read, before the assistant, is not seen: its parent is earlier.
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

// Only this turn's messages are waited for: older ones, answered or not, do not
// hold the end. No message handed: settled.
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

// A hand marker in a text is not enough: the id must be the one messageIDFor
// computes for that hand, since a line in anyone's text can carry a marker.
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

func lastNonHandUser(msgs []sessionMessage) int {
	last := -1
	for i, m := range msgs {
		if m.Role == "user" && !ownHand(m) {
			last = i
		}
	}
	return last
}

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

// A message still streaming is not read back: the answer is complete only when no
// assistant message after the turn's start is running.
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

func odeaTextLine(sid, text string) string {
	b, _ := json.Marshal(odeaEvent{Type: "odea_text", SessionID: sid, Part: odeaEventPart{Text: text}})
	return string(b)
}
