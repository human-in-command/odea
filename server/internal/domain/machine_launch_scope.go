package domain

import "odea/shared/apiv3"

const (
	MachineLaunchAll  = "all"
	MachineLaunchSome = "some"
	MachineLaunchNone = "none"
)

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

func MachineLaunchScopeOf(projects []MachineProject) (state string, launchable, counted int) {
	for _, project := range projects {
		if project.Missing || (project.Ignored && !project.Checked) {
			continue
		}
		counted++
		if project.Approved {
			launchable++
		}
	}
	state = MachineLaunchNone
	if launchable > 0 && launchable == counted {
		state = MachineLaunchAll
	} else if launchable > 0 {
		state = MachineLaunchSome
	}
	return state, launchable, counted
}
