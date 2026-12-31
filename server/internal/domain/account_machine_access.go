package domain

import (
	"encoding/json"
	"slices"
	"strconv"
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
		if !accountConcernsMachine(acc, declared, machine) {
			continue
		}
		observed := observedAccess(machine.Observed, acc.ID)
		access := EffectiveMachineAccountAccess(MachineAccessFacts{
			Account:        acc,
			MachineAllowed: MachineAllowedForAccount(acc, declared[machine.Name], machine.Choices),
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

func accountConcernsMachine(acc ToolAccount, declared map[string]json.RawMessage, machine MachineSnapshot) bool {
	_, named := declared[machine.Name]
	return named || observedAccess(machine.Observed, acc.ID) != nil ||
		acc.CredentialCustody == CredentialCustodyOdeaManaged || anyInstallationBinds(machine.Installations, acc.ID)
}

func MachineAllowedForAccount(acc ToolAccount, declaration []byte, choices []InventoryChoice) bool {
	machine, _ := ReadAccountMachine(declaration)
	state := machine.State
	var decided *InventoryChoice
	for i, choice := range choices {
		named := choice.Key != "" && (choice.Key == machine.Key || choice.Key == acc.Key || choice.Key == strconv.FormatInt(acc.ID, 10))
		if !named || normalizeAccountChoiceKind(choice.Kind) != ChoiceKindToolAccount {
			continue
		}
		if decided == nil || choice.DecidedAt.After(decided.DecidedAt) {
			decided, state = &choices[i], choice.State
		}
	}
	return normalizeInventoryState(state) != string(ToolAccountStateExcluded)
}

func normalizeAccountChoiceKind(kind string) ChoiceKind {
	normalized := ChoiceKind(strings.ToLower(strings.TrimSpace(kind)))
	if normalized == "compte" {
		return ChoiceKindToolAccount
	}
	return normalized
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
