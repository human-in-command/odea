package grok

import (
	"odea/connector/internal/contract"
	"odea/shared/apiv3"
)

var _ contract.AccessCapabilities = (*Agent)(nil)

func (*Agent) AcceptedAccess() []apiv3.AcceptedAccess {
	managed := contract.ToolManaged("xai", apiv3.AccessModeLogin, apiv3.AccessModeAPIKey)
	return append(managed, contract.KeyInEnvironment([]string{"xai"})...)
}
