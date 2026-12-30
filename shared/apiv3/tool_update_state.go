package apiv3

type ToolUpdateState string

const (
	ToolUpdateRequestedState  ToolUpdateState = "requested"
	ToolUpdateInProgressState ToolUpdateState = "in_progress"
)
