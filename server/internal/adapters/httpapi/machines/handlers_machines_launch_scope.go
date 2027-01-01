package machines

import (
	"odea/server/internal/domain"
	machinesports "odea/server/internal/ports/machines"
	"odea/shared/apiv3"
)

var launchScopeBlockedParts = map[apiv3.UnreadPart]bool{
	apiv3.UnreadPartInstallations:       true,
	apiv3.UnreadPartMachineChoices:      true,
	apiv3.UnreadPartIgnoredRepositories: true,
	apiv3.UnreadPartProjectIndex:        true,
}

func launchScopeBlocked(parts []apiv3.UnreadPart) bool {
	for _, part := range parts {
		if launchScopeBlockedParts[part] {
			return true
		}
	}
	return false
}

func machineLaunchScopeOf(machineID int64, rows []machinesports.OverviewInstallationRow, choicesByKind map[string]map[string]string, tools []string, repos []apiv3.MachineRepository) (apiv3.MachineLaunchState, int, int) {
	installations := make([]domain.Installation, 0, len(rows))
	for _, row := range rows {
		installations = append(installations, domain.Installation{
			ID:            row.ID,
			MachineID:     machineID,
			Tool:          row.Tool,
			ToolAccountID: row.ToolAccountID,
			Capabilities:  row.Capabilities,
			LaunchConsent: row.LaunchConsent,
		})
	}
	var choices []domain.InventoryChoice
	for kind, byKey := range choicesByKind {
		for key, state := range byKey {
			choices = append(choices, domain.InventoryChoice{MachineID: machineID, Kind: kind, Key: key, State: state})
		}
	}
	projects := make([]domain.MachineProject, 0, len(repos))
	for _, repo := range repos {
		projects = append(projects, domain.MachineProject{
			Checked:  repo.Checked,
			Ignored:  repo.Ignored,
			Missing:  repo.Missing,
			Approved: domain.MachineProjectApproved(tools, installations, repo.Name, repo.Path, choices),
		})
	}
	return domain.MachineLaunchScopeOf(projects)
}
