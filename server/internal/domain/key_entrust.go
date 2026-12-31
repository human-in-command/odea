package domain

import (
	"encoding/json"
	"slices"
	"strings"
)

func KeyEntrustStops(acc ToolAccount, declared map[string]json.RawMessage, machines []MachineSnapshot) []string {
	acc = WithSubscriptionAccess(acc)
	if acc.CredentialCustody != CredentialCustodyExternalTool {
		return nil
	}
	kept := acc
	kept.CredentialCustody = CredentialCustodyOdeaManaged
	var tools []string
	for _, machine := range machines {
		if !accountConcernsMachine(acc, declared, machine) || !MachineAllowedForAccount(acc, declared[machine.Name], machine.Choices) {
			continue
		}
		for _, inst := range machine.Installations {
			name := strings.ToLower(strings.TrimSpace(inst.Tool))
			if name == "" || slices.Contains(tools, name) {
				continue
			}
			today, _ := installationTakesAccount(inst, acc)
			after, _ := installationTakesAccount(inst, kept)
			if today && !after {
				tools = append(tools, name)
			}
		}
	}
	slices.Sort(tools)
	return tools
}
