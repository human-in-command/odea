package orchestration

import (
	"odea/shared/apiv3"
)

// One record per exchange of the runtime. The fields are in alphabetical order
// of their JSON keys, the order they have always been written in.

// launchTerminateParams asks a machine to stop a launch whose session has not
// declared itself.
type launchTerminateParams struct {
	Job            string `json:"job,omitempty"`
	Launch         int64  `json:"launch"`
	LaunchActionID int64  `json:"launch_action_id"`
	MachineID      int64  `json:"machine_id"`
	Mode           string `json:"mode"`
	Reason         string `json:"reason"`
	SessionKey     string `json:"session_key,omitempty"`
	Tool           string `json:"tool"`
	WithoutSession bool   `json:"without_session"`
}

type launchedJob struct {
	Job        string `json:"job"`
	SessionKey string `json:"session_key"`
}

// agoraTerminateResult records the result of a terminate gesture that has no
// process to ask.
type agoraTerminateResult struct {
	Detail string              `json:"detail"`
	Mode   apiv3.TerminateMode `json:"mode"`
	Status string              `json:"status"`
}
