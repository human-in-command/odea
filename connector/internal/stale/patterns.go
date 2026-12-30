// Package stale finds what on the machine still describes the old Agora. The
// detection, the installer's step and the tests share the list Patterns; the
// removal offered to the human keeps its strict rules (installation.V1Skill).
// A pattern that comes live again must leave the list (TestNoLivePattern).
package stale

import "strings"

type Pattern struct {
	Text string
}

// V1Routes: the routes only a v1 API skill names; installation.V1Skill reads them here.
var V1Routes = []string{"/conversations", "X-Agora-Agent", "X-Agora-Repo", "/onboarding/claude"}

// Patterns: the texts looked for; Find reports them in this order.
var Patterns = []Pattern{
	{"agora-watch"},
	{"agora-relay"},
	{"agora-hook"},
	{".config/agora/token"},
	{"/presence?agent="},
	{"AGORA_AUTHOR"},
	{"AGORA_MUTE"},
	{"X-Agora-Agent"},
	{"X-Agora-Repo"},
	{"/conversations"},
	{"/onboarding/claude"},
	// The guides of the v1 wake-up (old "## Agora" sections of
	// repositories). Not `/onboarding/` alone: `/v2/onboarding/agora/…`
	// serves the connector updates.
	{"/onboarding/watching"},
	{"/onboarding/guides"},
}

const MaxLines = 10

// Find returns the numbers of the lines (MaxLines at most) and the patterns found, in Patterns order.
func Find(content string) (lines []int, patterns []string) {
	seenSet := map[string]bool{}
	for i, l := range strings.Split(content, "\n") {
		touched := false
		for _, m := range Patterns {
			if strings.Contains(l, m.Text) {
				touched = true
				seenSet[m.Text] = true
			}
		}
		if touched && len(lines) < MaxLines {
			lines = append(lines, i+1)
		}
	}
	for _, m := range Patterns {
		if seenSet[m.Text] {
			patterns = append(patterns, m.Text)
		}
	}
	return lines, patterns
}

func Contains(content string) bool {
	for _, m := range Patterns {
		if strings.Contains(content, m.Text) {
			return true
		}
	}
	return false
}
