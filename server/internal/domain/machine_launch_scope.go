package domain

import "odea/shared/apiv3"

type MachineProject struct {
	Checked  bool
	Ignored  bool
	Missing  bool
	Approved bool
}

func MachineProjectApproved(tools []string, installations []Installation, name, folder string, choices []InventoryChoice) bool {
	for _, tool := range tools {
		if LaunchProjectStateOf(tool, installations, name, folder, "", choices) == apiv3.LaunchProjectApproved {
			return true
		}
	}
	return false
}

func MachineLaunchScopeOf(projects []MachineProject) (state apiv3.MachineLaunchState, launchable, counted int) {
	for _, project := range projects {
		if project.Missing || (project.Ignored && !project.Checked) {
			continue
		}
		counted++
		if project.Approved {
			launchable++
		}
	}
	state = apiv3.MachineLaunchNone
	if launchable > 0 && launchable == counted {
		state = apiv3.MachineLaunchAll
	} else if launchable > 0 {
		state = apiv3.MachineLaunchSome
	}
	return state, launchable, counted
}
