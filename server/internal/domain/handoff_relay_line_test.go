package domain

import (
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestHandoffLineNamesTheRelayWhenTheCodeIsKept(t *testing.T) {
	const former, moved = "a@m#abcde", "b@m#abcde"
	cases := []struct {
		name  string
		line  HandoffDetail
		want  string
		tools bool
	}{
		{"same code, same tool", HandoffDetail{Predecessor: former, Successor: former, Relay: 7}, "handoff: a@m#abcde, relay 7", false},
		{"same code, another tool", HandoffDetail{Predecessor: former, Successor: moved, Relay: 7, Changes: map[string][2]string{"tool": {"gemini", "claude-code"}, "model": {"x", "y"}}},
			"handoff: b@m#abcde, relay 7, " + WelcomeToolLabel("gemini") + " → " + WelcomeToolLabel("claude-code"), true},
		{"different codes", HandoffDetail{Predecessor: former, Successor: "a@m#fghij"}, "handoff: a@m#abcde handed over to a@m#fghij", false},
	}
	for _, example := range cases {
		example.line.Reason = "private"
		if got := HandoffTakeoverContent(example.line); got != example.want {
			t.Errorf("%s: %q, want %q", example.name, got, example.want)
		}
		content, shared, _ := sharedLine(t, InvitedEvent{Cause: InviteCauseHandoff, Handoff: &example.line})
		if content != example.want || shared.Handoff.Relay != example.line.Relay || shared.Handoff.Reason != "" {
			t.Errorf("%s shared: %q %+v", example.name, content, shared.Handoff)
		}
		if _, model := shared.Handoff.Changes["model"]; model || (len(shared.Handoff.Changes) == 1) != example.tools {
			t.Errorf("%s shared changes: %v", example.name, shared.Handoff.Changes)
		}
	}
}

func TestWelcomeSheetNamesTheSessionByNumberInItsHeader(t *testing.T) {
	data := WelcomeData{
		Access: "api", BaseURL: "http://odea", KeptCode: true,
		Identity:      WelcomeIdentity{Handle: "a@m", AgentType: "claude", Repo: "r"},
		Session:       WelcomeSessionInfo{ID: 42, Code: "k7m2p"},
		Birth:         WelcomeBirth{Kind: "successor"},
		TaskContract:  &TaskContract{},
		QuestionHuman: WelcomeAskHuman{},
	}
	sheet := RenderWelcomeSheet(data, time.Unix(0, 0))
	headers := regexp.MustCompile(`X-Odea-Session: ([^"\s;,]+)`).FindAllStringSubmatch(sheet, -1)
	if len(headers) == 0 {
		t.Fatalf("no example in the sheet:\n%s", sheet)
	}
	for _, header := range headers {
		if header[1] != "42" {
			t.Errorf("header %q", header[0])
		}
	}
	if strings.Count(sheet, "You keep the code of the session you succeed") != 1 {
		t.Errorf("the successor is not told it keeps the code:\n%s", sheet)
	}
}
