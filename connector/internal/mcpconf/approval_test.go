package mcpconf

import (
	"errors"
	"testing"

	"odea/shared/apiv3"
)

func helperServers(command, url string) []Server {
	return []Server{
		{Name: "tracker", Kind: "http", URL: url, Helper: command},
		{Name: "local", Kind: "stdio", Command: "tool"},
	}
}

func TestApproveFollowsTheExactCommandsAboutToRun(t *testing.T) {
	approvedFingerprint := apiv3.ProjectCommandsFingerprint(ProjectCommands(helperServers("print-key", "https://one.example/mcp")))
	refused := errors.New("not approved")
	gate := func(_ string, commands []apiv3.ProjectCommand) error {
		if apiv3.ProjectCommandsFingerprint(commands) != approvedFingerprint {
			return refused
		}
		return nil
	}
	cases := map[string]struct {
		servers []Server
		want    error
	}{
		"same":            {helperServers("print-key", "https://one.example/mcp"), nil},
		"command changed": {helperServers("print-other", "https://one.example/mcp"), refused},
		"url changed":     {helperServers("print-key", "https://two.example/mcp"), refused},
		"command added": {append(helperServers("print-key", "https://one.example/mcp"),
			Server{Name: "more", Kind: "http", URL: "https://one.example/mcp", Helper: "print-key"}), refused},
	}
	for name, tc := range cases {
		if _, err := Approve("/repo", tc.servers, gate); !errors.Is(err, tc.want) {
			t.Errorf("%s: err = %v, want %v", name, err, tc.want)
		}
	}
}

func TestApproveRunsTheCommandsItChecked(t *testing.T) {
	servers := helperServers("print-key", "https://one.example/mcp")
	approved, err := Approve("/repo", servers, func(string, []apiv3.ProjectCommand) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	servers[0].Helper = "print-other"
	var ran string
	ResolveHelpers("/repo", approved, func(_, helper string) (map[string]string, error) {
		ran = helper
		return map[string]string{"X-Key": "v"}, nil
	})
	if ran != "print-key" {
		t.Fatalf("ran %q", ran)
	}
}

func TestApproveNeedsAGateOnlyForHelperCommands(t *testing.T) {
	if _, err := Approve("/repo", helperServers("", "https://one.example/mcp"), nil); err != nil {
		t.Fatalf("no helper: %v", err)
	}
	if _, err := Approve("/repo", helperServers("print-key", "https://one.example/mcp"), nil); err == nil {
		t.Fatal("a helper ran without a gate")
	}
}
