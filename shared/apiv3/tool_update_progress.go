package apiv3

type ToolUpdateProgress struct {
	ActionID     int64             `json:"action_id"`
	State        ActionState       `json:"state"`
	Cause        ToolUpdateFailure `json:"cause,omitempty"`
	VersionAfter string            `json:"version_after,omitempty"`
}
