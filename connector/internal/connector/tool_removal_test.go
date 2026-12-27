package connector

import (
	"testing"

	"odea/connector/internal/config"
	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/shared/apiv3"
)

func TestRemovedToolSkippedUntilReinstalled(t *testing.T) {
	tool := &approvalTool{}
	conn := &Connector{
		Conf:          &config.MachineConfig{},
		Machine:       machine.LocalePath(),
		Tools:         []contract.Tool{tool},
		Journal:       func(string) {},
		states:        map[string]string{tool.Name(): "removed"},
		installations: map[string]*contract.Installation{tool.Name(): nil},
		repos:         map[string]repos{},
		choices:       Choices{"tools": {tool.Name(): "removed"}},
	}

	if served := conn.ServedTools(); len(served) != 0 {
		t.Fatalf("ServedTools while removed = %v, want empty", served)
	}
	bodyAbsent := conn.DeclarationBody()
	if len(bodyAbsent.Installations) != 0 {
		t.Fatalf("DeclarationBody installations while removed and absent = %+v, want empty", bodyAbsent.Installations)
	}
	if len(bodyAbsent.Inventory.Tools) != 1 || bodyAbsent.Inventory.Tools[0].Installed || bodyAbsent.Inventory.Tools[0].State != "removed" {
		t.Fatalf("Inventory.Tools while removed = %+v", bodyAbsent.Inventory.Tools)
	}

	// Tool is reinstalled on disk: DeclarationBody includes it so the server can reset removed -> detected.
	conn.mu.Lock()
	conn.installations[tool.Name()] = &contract.Installation{Binary: "/usr/local/bin/cursor-agent", Version: "1.0"}
	conn.mu.Unlock()
	if served := conn.ServedTools(); len(served) != 0 {
		t.Fatalf("ServedTools while still marked removed = %v, want empty until reset", served)
	}
	bodyReinstalled := conn.DeclarationBody()
	if len(bodyReinstalled.Installations) != 1 || bodyReinstalled.Installations[0].Tool != tool.Name() {
		t.Fatalf("DeclarationBody after reinstall = %+v, want installation included", bodyReinstalled.Installations)
	}
	if len(bodyReinstalled.Inventory.Tools) != 1 || !bodyReinstalled.Inventory.Tools[0].Installed {
		t.Fatalf("Inventory.Tools after reinstall = %+v, want Installed=true", bodyReinstalled.Inventory.Tools)
	}

	choices := ReadChoices(apiv3.ConnectorConfigResponse{
		Tools: map[string]apiv3.ChoiceState{tool.Name(): apiv3.ChoiceStateRemoved},
	})
	if st := ChosenState(choices, "tools", tool.Name()); st != "removed" {
		t.Fatalf("ChosenState(tools) = %q, want removed", st)
	}
	if st := ChosenState(choices, "roots", "/tmp"); st != "detected" {
		t.Fatalf("ChosenState(roots) = %q, want detected", st)
	}
}
