package gemini

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"odea/connector/internal/contract"
	"odea/shared/apiv3"
)

func TestUnapprovedHelperCommandsKeepTheGeminiBatch(t *testing.T) {
	agent := trialAgent(t)
	ran := 0
	agent.mcpHelper = func(string, string) (map[string]string, error) {
		ran++
		return map[string]string{"X-Key": "v"}, nil
	}
	agent.gate = func(string, []apiv3.ProjectCommand) error {
		return contract.NewProjectCommandsRefusal("unknown model: not approved")
	}
	var events []contract.TurnResult
	agent.OnTurn(func(r contract.TurnResult) { events = append(events, r) })
	conv := &conversation{Key: "kcmd", Job: "kcmd", Folder: t.TempDir()}
	raw := `{"mcpServers":{"tracker":{"type":"http","url":"https://one.example/mcp","headersHelper":"print-key"}}}`
	if err := os.WriteFile(filepath.Join(conv.Folder, ".mcp.json"), []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	agent.retain(conv)
	deliverer := &agentDelivery{tool: agent, key: conv.Key}

	_, err := agent.acpMCPServers(conv.Folder, nil)
	if !errors.Is(err, contract.ProjectCommandsRefusal) || ran != 0 {
		t.Fatalf("err = %v, helper runs = %d", err, ran)
	}
	if got := deliverer.acpStartFailed(conv, err); got != turnFailed {
		t.Fatalf("outcome = %d, want turnFailed (retried)", got)
	}
	if len(events) != 1 || events[0].GaveUp {
		t.Fatalf("events = %+v", events)
	}
	agent.gate = allowCommands
	if _, err := agent.acpMCPServers(conv.Folder, nil); err != nil || ran != 1 {
		t.Fatalf("approved commands run: err = %v, runs = %d", err, ran)
	}
}
