package tools

import (
	"slices"
	"testing"

	"odea/connector/internal/contract"
	"odea/connector/internal/tools/claude"
	"odea/connector/internal/tools/cursor"
	"odea/connector/internal/tools/dsh"
	"odea/connector/internal/tools/gemini"
	"odea/connector/internal/tools/grok"
	"odea/connector/internal/tools/opencode"
	"odea/connector/internal/tools/pi"
	"odea/connector/internal/tools/vibe"
	"odea/shared/apiv3"
)

var permissionProbes = []string{contract.BypassPermissions, "plan", "nonsense"}

func startedArguments(t *testing.T, tool, permission string) ([]string, string) {
	t.Helper()
	var argv []string
	var err error
	var always string
	switch tool {
	case claude.Tool:
		argv, err = claude.LaunchCommand("claude", contract.Launch{Permission: permission, Name: "n", Instruction: "go"})
		always = permission
	case cursor.AgentTool:
		argv, _, err = cursor.AgentCommand("linux", "cursor-agent", cursor.Turn{Invite: "go"})
		always = "--force"
	case gemini.Tool:
		argv, err = gemini.ACPCommand("agy", nil)
		always = "--dangerously-skip-permissions"
	case grok.Tool:
		argv, err = grok.GrokCommand("linux", "grok", grok.Turn{Invite: "go"})
		always = "--always-approve"
	case opencode.Tool:
		argv, err = opencode.OpenCodeCommand("linux", "opencode", opencode.Turn{Invite: "go"})
		always = "--auto"
	case pi.Tool:
		argv, err = pi.PiCommand("linux", "pi", pi.Turn{Invite: "go", SessionID: "0d9f4c1e-1111-4222-8333-123456789abc"})
		always = "--no-approve"
	case vibe.Tool:
		argv, err = vibe.VibeCommand("linux", "vibe", vibe.Turn{Invite: "go"})
		always = "--auto-approve"
	case dsh.Tool:
		argv, err = dsh.DshCommand("linux", "dsh", dsh.Turn{Invite: "go"})
		always = "workspace-write"
	}
	if err != nil && permission != "nonsense" {
		t.Fatalf("%s: %v", tool, err)
	}
	return argv, always
}

func TestEveryLaunchingToolDeclaresWhatItDoesWithThePermission(t *testing.T) {
	followed, limited, ignored, refused := apiv3.PermissionFollowed, apiv3.PermissionWritesLimited, apiv3.PermissionIgnored, apiv3.PermissionRefused
	unprompted := []apiv3.PermissionEffect{followed, ignored, ignored}
	want := map[string][]apiv3.PermissionEffect{
		"claude-code":    {followed, followed, refused},
		"zcode":          {followed, followed, refused},
		"codex":          {followed, limited, limited},
		dsh.Tool:         {limited, limited, limited},
		cursor.AgentTool: unprompted,
		gemini.Tool:      unprompted,
		grok.Tool:        unprompted,
		opencode.Tool:    unprompted,
		pi.Tool:          unprompted,
		vibe.Tool:        unprompted,
	}
	for _, tool := range all(t) {
		if _, launches := tool.(contract.Launches); !launches {
			continue
		}
		reader, ok := tool.(contract.ReadsPermission)
		if !ok {
			t.Errorf("%s launches without declaring its permission effect", tool.Name())
			continue
		}
		for rank, value := range permissionProbes {
			effect := reader.PermissionEffect(value)
			if effects := want[tool.Name()]; len(effects) != len(permissionProbes) || effect != effects[rank] {
				t.Errorf("%s %q: effect %q, want %v", tool.Name(), value, effect, effects)
			}
			if mode, shows := tool.(contract.LaunchMode); shows && mode.LaunchModeFor(value) != "" && effect != followed {
				t.Errorf("%s %q: the welcome sheet shows a mode the tool does not follow", tool.Name(), value)
			}
			argv, expected := startedArguments(t, tool.Name(), value)
			if expected == "" || (effect == refused && tool.Name() == claude.Tool) {
				continue
			}
			if !slices.Contains(argv, expected) {
				t.Errorf("%s %q: started with %q, want %q", tool.Name(), value, argv, expected)
			}
		}
	}
}
