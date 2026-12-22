package ui

import (
	"testing"
	"time"

	uiports "odea/server/internal/ports/ui"
)

func TestMapForYouDisconnectionsUsesCatalogToolDisplayName(t *testing.T) {
	t.Parallel()

	since := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	got := mapForYouDisconnections([]uiports.UIForYouDisconnectionRow{
		{
			MachineID:     1,
			Machine:       "workstation",
			Tool:          "claude-code",
			Since:         &since,
			Reason:        "offline",
			Reconnectable: true,
		},
		{
			MachineID: 1,
			Machine:   "workstation",
			Tool:      "vibe",
		},
		{
			MachineID: 1,
			Machine:   "workstation",
			Tool:      "dsh",
		},
		{
			MachineID: 1,
			Machine:   "workstation",
			Tool:      "cursor-agent",
		},
		{
			MachineID: 2,
			Machine:   "laptop",
			Tool:      "custom-unknown-cli",
		},
		{
			MachineID: 3,
			Machine:   "server",
			Tool:      "",
		},
	})

	wantNames := []string{
		"Claude Code",
		"Mistral Vibe",
		"DeepSeek Harness",
		"Cursor",
		"custom-unknown-cli",
		"the tool",
	}
	if len(got) != len(wantNames) {
		t.Fatalf("len(got) = %d, want %d", len(got), len(wantNames))
	}
	for i, want := range wantNames {
		if got[i].ToolName == "" {
			t.Errorf("row %d (tool=%q): ToolName must not be empty", i, got[i].Tool)
		}
		if got[i].ToolName != want {
			t.Errorf("row %d (tool=%q): ToolName = %q, want %q", i, got[i].Tool, got[i].ToolName, want)
		}
	}
}
