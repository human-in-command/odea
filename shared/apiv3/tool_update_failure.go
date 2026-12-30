package apiv3

import (
	"slices"
)

type ToolUpdateFailure string

const (
	ToolUpdateToolBusy         ToolUpdateFailure = "tool_busy"
	ToolUpdateFailed           ToolUpdateFailure = "update_failed"
	ToolUpdateVersionUnchanged ToolUpdateFailure = "version_unchanged"
)

func ToolUpdateFailures() []ToolUpdateFailure {
	return []ToolUpdateFailure{ToolUpdateToolBusy, ToolUpdateFailed, ToolUpdateVersionUnchanged}
}

func (f ToolUpdateFailure) Known() bool {
	return slices.Contains(ToolUpdateFailures(), f)
}
