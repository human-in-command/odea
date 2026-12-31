package vibe

import (
	"odea/connector/internal/contract"
	"odea/shared/apiv3"
)

var _ contract.AccessCapabilities = (*Agent)(nil)

func (*Agent) AcceptedAccess() []apiv3.AcceptedAccess {
	return append(contract.ToolManaged("mistral", apiv3.AccessModeAPIKey), contract.KeyInEnvironment([]string{"mistral"})...)
}
