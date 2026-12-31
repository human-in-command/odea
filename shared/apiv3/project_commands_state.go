package apiv3

type ProjectCommandState string

const (
	ProjectCommandsPending  ProjectCommandState = "pending"
	ProjectCommandsChanged  ProjectCommandState = "changed"
	ProjectCommandsApproved ProjectCommandState = "approved"
)

func AllProjectCommandStates() []ProjectCommandState {
	return []ProjectCommandState{ProjectCommandsPending, ProjectCommandsChanged, ProjectCommandsApproved}
}
