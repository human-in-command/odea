package orchestration

import (
	"encoding/json"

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

// launchedJob is what a launch result says of the process it started.
type launchedJob struct {
	Job        string `json:"job"`
	SessionKey string `json:"session_key"`
}

// sessionEffortParams asks a machine to change a session's reasoning effort.
type sessionEffortParams struct {
	MachineID  int64  `json:"machine_id"`
	Reasoning  string `json:"reasoning"`
	SessionID  int64  `json:"session_id"`
	SessionKey string `json:"session_key"`
	Tool       string `json:"tool"`
}

// agoraTerminateParams and agoraTerminateResult record a terminate gesture that
// has no process to ask.
type agoraTerminateParams struct {
	Comment   string              `json:"comment,omitempty"`
	EndReason string              `json:"end_reason"`
	Mode      apiv3.TerminateMode `json:"mode"`
	Reason    string              `json:"reason"`
	SessionID int64               `json:"session_id"`
}

type agoraTerminateResult struct {
	Detail string              `json:"detail"`
	Mode   apiv3.TerminateMode `json:"mode"`
	Status string              `json:"status"`
}

// permissionRefusedDetails records an answer to a permission request that was
// refused.
type permissionRefusedDetails struct {
	Decision        string `json:"decision"`
	InputSHA256     string `json:"input_sha256"`
	InputSHA256Seen string `json:"input_sha256_seen"`
	Refusal         string `json:"refusal"`
	RequestID       string `json:"request_id"`
	SessionID       int64  `json:"session_id"`
	Tool            string `json:"tool"`
}

// permissionAnsweredDetails records the answer to a permission request.
type permissionAnsweredDetails struct {
	Decision        string `json:"decision"`
	InputSHA256     string `json:"input_sha256"`
	InputSHA256Seen string `json:"input_sha256_seen"`
	Reason          string `json:"reason"`
	RequestID       string `json:"request_id"`
	SessionID       int64  `json:"session_id"`
	State           string `json:"state"`
	Tool            string `json:"tool"`
}

// permissionClosedDetails records a permission request closed without an
// answer: by whom, and why when a reason is given.
type permissionClosedDetails struct {
	By        string  `json:"by"`
	Reason    *string `json:"reason,omitempty"`
	RequestID string  `json:"request_id"`
	State     string  `json:"state"`
}

// sessionCapabilities is what a session stores of what its tool can do. A
// capability's value is free: each tool and connector version reports its own.
type sessionCapabilities struct {
	Missing      map[string]json.RawMessage `json:"missing"`
	MissingKinds map[string]string          `json:"missing_kinds,omitempty"`
	Present      map[string]json.RawMessage `json:"present"`
	Version      string                     `json:"version"`
}
