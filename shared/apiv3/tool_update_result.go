package apiv3

type ToolUpdateResult struct {
	Cause         ToolUpdateFailure `json:"cause,omitempty"`
	VersionAfter  string            `json:"version_after,omitempty"`
	VersionBefore string            `json:"version_before,omitempty"`
}
