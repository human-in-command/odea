package claude

import (
	"strings"
	"testing"

	"odea/connector/internal/config"
	"odea/connector/internal/contract"
)

func TestLinkedConversationFollowsConfiguredPermission(t *testing.T) {
	for _, tc := range []struct {
		name, configured, want string
		journaled              bool
	}{
		{"empty", "", "bypassPermissions", false},
		{"accepted", "plan", "plan", false},
		{"unknown", "plna", "default", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tool := newBench(t).c
			tool.conf = &config.ToolConfig{Permission: tc.configured}
			var journal []string
			tool.Journal = func(line string) { journal = append(journal, line) }
			tool.linkUp("key-1", contract.Signal{})
			if got := tool.byKey("key-1").Mode; got != tc.want {
				t.Errorf("mode = %q, want %q", got, tc.want)
			}
			all := strings.Join(journal, "\n")
			named := strings.Contains(all, `"plna"`) && strings.Contains(all, "tools.claude-code.permission") &&
				strings.Contains(all, strings.Join(Permissions, ", "))
			if named != tc.journaled {
				t.Errorf("journal = %q", journal)
			}
		})
	}
}
