package apiv3

type ProjectLaunchState string

const (
	ProjectLaunchLaunchable  ProjectLaunchState = "launchable"
	ProjectLaunchToApprove   ProjectLaunchState = "to_approve"
	ProjectLaunchExcluded     ProjectLaunchState = "excluded"
	ProjectLaunchUnavailable ProjectLaunchState = "unavailable"
)

func AllProjectLaunchStates() []ProjectLaunchState {
	return []ProjectLaunchState{ProjectLaunchLaunchable, ProjectLaunchToApprove, ProjectLaunchExcluded, ProjectLaunchUnavailable}
}

func (s ProjectLaunchState) Valid() bool {
	switch s {
	case ProjectLaunchLaunchable, ProjectLaunchToApprove, ProjectLaunchExcluded, ProjectLaunchUnavailable:
		return true
	default:
		return false
	}
}
