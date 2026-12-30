package operations

import (
	"fmt"
	"strings"

	"odea/shared/apiv3"
)

func accountLines(accounts []apiv3.OverviewToolAccount, machine string) []string {
	var lines []string
	for _, account := range accounts {
		for _, entry := range account.Machines {
			if entry.Machine != machine || !offeredAccountState(entry.State) {
				continue
			}
			name := account.Label
			if name == "" {
				name = account.ProviderLabel
			}
			line := fmt.Sprintf("  account %d · %s (%s, %s)", account.ID, name, account.Provider, account.Type)
			if len(entry.Tools) > 0 {
				line += " · " + strings.Join(entry.Tools, ", ")
			}
			lines = append(lines, line)
		}
	}
	return lines
}

func offeredAccountState(state apiv3.ToolAccountState) bool {
	return state == apiv3.ToolAccountStateDetected || state == apiv3.ToolAccountStateConfirmed
}
