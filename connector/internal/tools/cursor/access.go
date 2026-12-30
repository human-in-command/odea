package cursor

import (
	"odea/connector/internal/contract"
	"odea/shared/apiv3"
)

var _ contract.AccessCapabilities = (*Agent)(nil)

func (*Agent) AcceptedAccess() []apiv3.AcceptedAccess {
	return contract.ToolManaged("cursor", apiv3.AccessModeLogin)
}

var _ contract.AccessCapabilities = (*IDE)(nil)

func (*IDE) AcceptedAccess() []apiv3.AcceptedAccess {
	return []apiv3.AcceptedAccess{}
}
