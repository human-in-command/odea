package zcode

import (
	"odea/connector/internal/contract"
	"odea/shared/apiv3"
)

var _ contract.AccessCapabilities = (*ZCode)(nil)

func (*ZCode) AcceptedAccess() []apiv3.AcceptedAccess {
	return contract.ToolManaged("zai", apiv3.AccessModeLogin)
}
