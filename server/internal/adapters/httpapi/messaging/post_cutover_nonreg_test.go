package messaging

import (
	"testing"
)

func TestReactionAliasResolutionUnit(t *testing.T) {
	cases := map[string]string{
		"d-accord":  "👍",
		"D-ACCORD":  "👍",
		"bien-joue": "🎉",
		"merci":     "🙏",
		"vas-y":     "🚀",
		"🔥":         "🔥",
	}
	for raw, want := range cases {
		if got := resolveReactionAlias(raw); got != want {
			t.Errorf("resolveReactionAlias(%q) = %q, want %q", raw, got, want)
		}
	}
}
