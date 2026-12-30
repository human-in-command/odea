package domain

import "odea/shared/apiv3"

type MachineService string

const (
	MachineServes     MachineService = "serves"
	MachineAwaitsTool MachineService = "awaits_tool"
	MachineCannot     MachineService = "cannot"
)

func AccountServiceOnMachine(state string, code apiv3.QuotaReadCode, tools []string, decisions ToolDecisions) MachineService {
	if !MachineServesAccount(state, code) {
		return MachineCannot
	}
	if len(tools) == 0 {
		return MachineServes
	}
	out := MachineCannot
	for _, tool := range tools {
		switch decisions.StateOf(tool) {
		case "", "confirmed":
			return MachineServes
		case "detected":
			out = MachineAwaitsTool
		}
	}
	return out
}
