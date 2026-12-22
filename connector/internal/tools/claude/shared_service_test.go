package claude

import "testing"

func TestIsSharedService(t *testing.T) {
	cases := []struct {
		argv []string
		want bool
	}{
		{[]string{"/home/u/.local/share/claude/versions/2.1.0", "daemon", "run", "--origin", "transient"}, true},
		{[]string{"node", "/usr/lib/node_modules/@anthropic-ai/claude-code/cli.js", "daemon", "run"}, true},
		{[]string{"claude", "daemon", "status"}, false},
		{[]string{"claude", "-p", "daemon"}, false},
		{[]string{"other", "daemon", "run"}, false},
		{nil, false},
	}
	for _, tc := range cases {
		if got := (&Claude{}).IsSharedService(tc.argv); got != tc.want {
			t.Errorf("IsSharedService(%q) = %v", tc.argv, got)
		}
	}
}
