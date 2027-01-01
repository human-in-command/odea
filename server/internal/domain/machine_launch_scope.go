package domain

const (
	MachineLaunchAll  = "all"
	MachineLaunchSome = "some"
	MachineLaunchNone = "none"
)

type MachineProject struct {
	Checked bool
	Ignored bool
	Missing bool
}

func MachineLaunchScopeOf(projects []MachineProject, hasLaunchableTool bool) (state string, launchable, counted int) {
	for _, project := range projects {
		if project.Missing || (project.Ignored && !project.Checked) {
			continue
		}
		counted++
		if hasLaunchableTool && project.Checked {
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
