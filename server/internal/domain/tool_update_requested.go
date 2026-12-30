package domain

import "odea/shared/apiv3"

type ToolUpdateRequested struct {
	MachineID int64
	ActionID  int64
	State     apiv3.ToolUpdateState
}
