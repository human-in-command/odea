package opencode

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"odea/connector/internal/tools/opencode/driver"
	"odea/connector/internal/tools/turnspine"
)

type sessionMessage = driver.SessionMessage

func fetchMessages(hc *http.Client, drv driver.Driver, url, pw, sid string, limit int) ([]sessionMessage, int, error) {
	if drv == nil {
		drv = driverByMajor("1")
	}
	target := url + drv.MessagesPath(sid, limit)
	req, err := http.NewRequest(http.MethodGet, target, nil)
	if err != nil {
		return nil, 0, err
	}
	req.SetBasicAuth(serverUser, pw)
	resp, err := hc.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, 0, fmt.Errorf("messages: %s", resp.Status)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return nil, 0, err
	}
	return drv.ParseMessages(raw)
}

// The cap is reached before the first message handed: asking again will not change it.
var errTruncated = errors.New("messages: the last ones read do not reach the first one handed")

// Past maxLimit the reading fails: a truncated listing is never taken for "not seen".
func fetchSince(hc *http.Client, drv driver.Driver, url, pw, sid, floor string) ([]sessionMessage, error) {
	for limit := finalLimit; ; limit *= 4 {
		msgs, rawCount, err := fetchMessages(hc, drv, url, pw, sid, limit)
		if err != nil {
			return nil, err
		}
		if rawCount < limit || floor == "" || (len(msgs) > 0 && msgs[0].ID <= floor) {
			return msgs, nil
		}
		if limit*4 > maxLimit {
			return nil, errTruncated
		}
	}
}

func parseMessages(raw []byte) ([]sessionMessage, error) {
	msgs, _, err := driverByMajor("1").ParseMessages(raw)
	return msgs, err
}

func answeredUsers(msgs []sessionMessage) []sessionMessage {
	return driverByMajor("1").AnsweredUsers(msgs)
}

func settled(msgs []sessionMessage) bool {
	return driverByMajor("1").Settled(msgs, ownHand)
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
	return enteredLinesWith(driverByMajor("1"), sid, msgs)
}

func enteredLinesWith(drv driver.Driver, sid string, msgs []sessionMessage) []string {
	if drv == nil {
		drv = driverByMajor("1")
	}
	var lines []string
	for _, m := range drv.AnsweredUsers(msgs) {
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
