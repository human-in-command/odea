package domain

import (
	"fmt"
	"strings"
	"time"

	"odea/shared/apiv3"
)

const (
	ActionTypeHostToolUpdate = apiv3.ActionHostToolUpdate

	maxAvailableVersionLength = 64
)

type ToolUpdateRequest struct {
	Machine      string
	Tool         string
	Installed    string
	Available    string
	Capabilities []byte
	Online       bool
}

func CanUpdateTool(capabilities []byte) bool {
	_, capable := ReadCapabilities(capabilities).Present[ActionTypeHostToolUpdate]
	return capable
}

func CheckToolUpdateRequest(request ToolUpdateRequest) *Refusal {
	if !CanUpdateTool(request.Capabilities) {
		return Conflict(apiv3.CodeToolUpdateUnsupported,
			fmt.Sprintf("Odea cannot update tool %q on machine %q.", request.Tool, request.Machine),
			"Update it on the machine itself, or update the machine's connector if it is old.")
	}
	if !request.Online {
		return Conflict(apiv3.CodeMachineAway,
			fmt.Sprintf("Machine %q is away.", request.Machine),
			"Start its connector, then ask again.")
	}
	if !apiv3.NewerToolVersion(request.Available, request.Installed) {
		return Conflict(apiv3.CodeNoNewerVersion,
			fmt.Sprintf("No newer version of tool %q is known on machine %q.", request.Tool, request.Machine),
			"Wait for the machine to declare a newer version.")
	}
	return nil
}

func ReadAvailableVersion(version, checkedAt string) (string, *time.Time) {
	version = strings.TrimPrefix(strings.TrimSpace(version), "v")
	checked, err := time.Parse(time.RFC3339, strings.TrimSpace(checkedAt))
	if _, ok := apiv3.VersionNumbers(version); !ok || err != nil || len(version) > maxAvailableVersionLength {
		return "", nil
	}
	checked = checked.UTC()
	return version, &checked
}

func ToolUpdateOutcome(state, requestedFrom string, reported apiv3.ToolUpdateResult) (string, apiv3.ToolUpdateResult) {
	outcome := apiv3.ToolUpdateResult{VersionBefore: reported.VersionBefore, VersionAfter: reported.VersionAfter}
	if outcome.VersionBefore == "" {
		outcome.VersionBefore = requestedFrom
	}
	switch {
	case state != ActionStateDone:
		outcome.Cause = reported.Cause
		if !outcome.Cause.Known() {
			outcome.Cause = apiv3.ToolUpdateFailed
		}
	case outcome.VersionAfter == "":
		outcome.Cause = apiv3.ToolUpdateFailed
	case outcome.VersionAfter == outcome.VersionBefore:
		outcome.Cause = apiv3.ToolUpdateVersionUnchanged
	default:
		return ActionStateDone, outcome
	}
	return ActionStateFailed, outcome
}

func ReadToolUpdate(actionID int64, state string, result []byte) apiv3.ToolUpdateProgress {
	progress := apiv3.ToolUpdateProgress{ActionID: actionID, State: apiv3.ActionState(state)}
	reported, _ := apiv3.DecodeActionParameters[apiv3.ToolUpdateResult](result)
	switch state {
	case ActionStateRequested, ActionStateInProgress:
	case ActionStateDone:
		progress.VersionAfter = reported.VersionAfter
	default:
		progress.State = apiv3.ActionStateFailed
		progress.Cause = reported.Cause
		if !progress.Cause.Known() {
			progress.Cause = apiv3.ToolUpdateFailed
		}
	}
	return progress
}
