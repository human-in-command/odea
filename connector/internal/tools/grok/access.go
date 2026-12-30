package grok

import (
	"odea/connector/internal/contract"
	"odea/shared/apiv3"
)

var _ contract.AccessCapabilities = (*Agent)(nil)

func (*Agent) AcceptedAccess() []apiv3.AcceptedAccess {
	return contract.ToolManaged("xai", apiv3.AccessModeLogin, apiv3.AccessModeAPIKey)
}
