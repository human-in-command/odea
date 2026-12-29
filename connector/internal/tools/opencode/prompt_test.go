package opencode

import (
	"strings"
	"testing"

	"odea/shared/apiv3"
)

func TestFirstPromptEmbeddedLaunchBrief(t *testing.T) {
	t.Parallel()
	fallback := "Launch brief title\n\n" + apiv3.LaunchCommandFallbackNotice
	fullWelcome := "ident\nWelcome\n\n" + apiv3.LaunchBriefHeading + "\n\n" + strings.Repeat("b", 20_000) + "\n"

	prompt, note := firstPrompt(fullWelcome, func() string { return "short" }, fallback, "[…]", "linux")
	if note != "" || prompt != fullWelcome || strings.Contains(prompt, "odea welcome --full") {
		t.Fatalf("embedded brief should omit fallback stub: note=%q hasStub=%v", note, strings.Contains(prompt, "odea welcome --full"))
	}

	oversized := "ident\n\n" + apiv3.LaunchBriefHeading + "\n\n" + strings.Repeat("x", maxPrompt("linux")+100)
	prompt, note = firstPrompt(oversized, func() string { return "short" }, fallback, "[…]", "linux")
	if !strings.Contains(note, "short sheet") || !strings.Contains(prompt, "odea welcome --full") {
		t.Fatalf("short sheet fallback should keep stub: note=%q", note)
	}

	prompt, note = firstPrompt(oversized, func() string { return strings.Repeat("s", maxPrompt("linux")) }, fallback, "[…]", "linux")
	if !strings.Contains(note, "one-line fallback") || !strings.Contains(prompt, "odea welcome --full") {
		t.Fatalf("one-line fallback should keep stub: note=%q", note)
	}

	prompt, note = firstPrompt("ident\nfiche", nil, "short brief", "[…]", "linux")
	if note != "" || prompt != "ident\nfiche\n\nshort brief" {
		t.Fatalf("short brief should join as before: note=%q prompt=%q", note, prompt)
	}
}
