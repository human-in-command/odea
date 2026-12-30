package domain

import (
	"encoding/json"
	"slices"
	"strings"
)

type AccountMachineAccess struct {
	MachineName   string
	Access        MachineAccountAccess
	ReconnectTool string
}

func AccountMachineAccesses(acc ToolAccount, declared map[string]json.RawMessage, machines []MachineSnapshot) []AccountMachineAccess {
	acc = WithSubscriptionAccess(acc)
	out := make([]AccountMachineAccess, 0, len(machines))
	for _, machine := range machines {
		observed := observedAccess(machine.Observed, acc.ID)
		raw, named := declared[machine.Name]
		concerned := named || observed != nil || acc.CredentialCustody == CredentialCustodyOdeaManaged ||
			anyInstallationBinds(machine.Installations, acc.ID)
		if !concerned {
			continue
		}
		access := EffectiveMachineAccountAccess(MachineAccessFacts{
			Account:        acc,
			MachineAllowed: !machineExcluded(raw),
			MachineOnline:  machine.Online,
			Installations:  machine.Installations,
			Observed:       observed,
		})
		access.MachineID = machine.ID
		out = append(out, AccountMachineAccess{
			MachineName:   machine.Name,
			Access:        access,
			ReconnectTool: reconnectTool(acc, access.State, machine.Installations),
		})
	}
	return out
}

func machineExcluded(declaration []byte) bool {
	machine, ok := ReadAccountMachine(declaration)
	return ok && normalizeInventoryState(machine.State) == string(ToolAccountStateExcluded)
}

func observedAccess(observed []MachineAccountAccess, accountID int64) *MachineAccountAccess {
	for _, access := range observed {
		if access.ToolAccountID == accountID {
			return &access
		}
	}
	return nil
}

func reconnectTool(acc ToolAccount, state AccessState, installations []Installation) string {
	if acc.AccessMode != AccessModeLogin || state != AccessStateExpired && state != AccessStateMissing {
		return ""
	}
	var tools []string
	for _, inst := range installations {
		takes, _ := installationTakesAccount(inst, acc)
		if (takes || InstallationBindsAccount(inst, acc.ID)) && IsReconnectableTool(inst.Tool) {
			tools = append(tools, strings.ToLower(inst.Tool))
		}
	}
	if len(tools) == 0 {
		return ""
	}
	return slices.Min(tools)
}
