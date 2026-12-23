package domain

import "odea/shared/apiv3"

// AllActionTypes is the closed list of actions.type values. Former names are
// rewritten by migration 000087 and refused by the table since.
func AllActionTypes() []string {
	return append(ConnectorActionTypes(),
		ActionTypeSessionCompact,
		ActionTypeSessionPermission,
		ActionTypePermissionWait,
	)
}

// ConnectorActionTypes are the types a machine connector claims and executes;
// the others wait for a human or for the running session.
func ConnectorActionTypes() []string {
	return apiv3.MachineActionTypes()
}
