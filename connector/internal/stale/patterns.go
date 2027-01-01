// The removal offered to the human keeps its strict rules (installation.V1Skill).
// A pattern that comes live again must leave the list (TestNoLivePattern).
package stale

import "strings"

type Pattern struct {
	Text string
}

var V1Routes = []string{"/conversations", "X-Agora-Agent", "X-Agora-Repo", "/onboarding/claude"}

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
	// Not `/onboarding/` alone: `/v2/onboarding/agora/…` serves the connector updates.
	{"/onboarding/watching"},
	{"/onboarding/guides"},
}

const MaxLines = 10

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
