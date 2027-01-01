package domain

import "odea/shared/apiv3"

// Former names are rewritten by migration 000087 and refused by the table since.
func AllActionTypes() []string {
	return append(ConnectorActionTypes(),
		ActionTypeSessionCompact,
		ActionTypeSessionPermission,
		ActionTypePermissionWait,
	)
}

func ConnectorActionTypes() []string {
	return apiv3.MachineActionTypes()
}
