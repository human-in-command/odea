package turnspine

import (
	"strings"
	"testing"

	"odea/shared/apiv3"
)

func TestFirstPromptEmbeddedLaunchBrief(t *testing.T) {
	t.Parallel()
	fallback := "Launch brief title\n\n" + apiv3.LaunchCommandFallbackNotice
	briefBody := strings.Repeat("b", 20_000)
	fullWelcome := "Odea — identity\nWelcome body\n\n" + apiv3.LaunchBriefHeading + "\n\n" + briefBody + "\n"

	t.Run("full welcome with embedded brief omits fallback stub", func(t *testing.T) {
		t.Parallel()
		prompt, note := FirstPrompt(fullWelcome, func() string { return "short sheet" }, fallback, "[…]", "linux")
		if note != "" {
			t.Fatalf("unexpected note: %q", note)
		}
		if prompt != fullWelcome {
			t.Fatalf("expected prompt to equal fullWelcome, got len=%d vs %d", len(prompt), len(fullWelcome))
		}
		if strings.Contains(prompt, apiv3.LaunchCommandFallbackNotice) || strings.Contains(prompt, "odea welcome --full") {
			t.Fatalf("fallback stub should be omitted when full brief is already embedded")
		}
	})

	t.Run("full welcome near limit still fits when fallback stub is omitted", func(t *testing.T) {
		t.Parallel()
		max := MaxPrompt("linux")
		prefix := "Odea — identity\n\n" + apiv3.LaunchBriefHeading + "\n\n"
		nearMaxWelcome := prefix + strings.Repeat("x", max-len(prefix)-10)
		prompt, note := FirstPrompt(nearMaxWelcome, func() string { return "short sheet" }, fallback, "[…]", "linux")
		if note != "" {
			t.Fatalf("unexpected note: %q", note)
		}
		if prompt != nearMaxWelcome {
			t.Fatalf("expected near-max welcome to fit without falling back to short sheet")
		}
	})

	t.Run("short sheet fallback keeps odea welcome --full stub", func(t *testing.T) {
		t.Parallel()
		oversizedWelcome := "Odea — identity\n\n" + apiv3.LaunchBriefHeading + "\n\n" + strings.Repeat("x", MaxPrompt("linux")+100)
		prompt, note := FirstPrompt(oversizedWelcome, func() string { return "short sheet" }, fallback, "[…]", "linux")
		if !strings.Contains(note, "short sheet") {
			t.Fatalf("expected short sheet fallback note, got %q", note)
		}
		if !strings.Contains(prompt, apiv3.LaunchCommandFallbackNotice) || !strings.Contains(prompt, "odea welcome --full") {
			t.Fatalf("expected fallback stub to be kept on short sheet fallback: %q", prompt)
		}
	})

	t.Run("one-line welcome fallback keeps odea welcome --full stub", func(t *testing.T) {
		t.Parallel()
		oversizedWelcome := "Odea — identity\n\n" + apiv3.LaunchBriefHeading + "\n\n" + strings.Repeat("x", MaxPrompt("linux")+100)
		oversizedShort := strings.Repeat("s", MaxPrompt("linux"))
		prompt, note := FirstPrompt(oversizedWelcome, func() string { return oversizedShort }, fallback, "[…]", "linux")
		if !strings.Contains(note, "one-line fallback") {
			t.Fatalf("expected one-line fallback note, got %q", note)
		}
		if !strings.Contains(prompt, apiv3.LaunchCommandFallbackNotice) || !strings.Contains(prompt, "odea welcome --full") {
			t.Fatalf("expected fallback stub to be kept on one-line fallback: %q", prompt)
		}
	})

	t.Run("short brief not embedded in welcome is joined as before", func(t *testing.T) {
		t.Parallel()
		welcome := "Odea — identity\nWelcome body"
		shortBrief := "Implement #3089."
		prompt, note := FirstPrompt(welcome, nil, shortBrief, "[…]", "linux")
		if note != "" || prompt != welcome+"\n\n"+shortBrief {
			t.Fatalf("unexpected result: note=%q prompt=%q", note, prompt)
		}
	})
}
