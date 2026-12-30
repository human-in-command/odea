package opencode

import (
	"maps"
	"slices"

	"odea/connector/internal/contract"
	"odea/shared/apiv3"
)

var _ contract.AccessCapabilities = (*Agent)(nil)

func (*Agent) AcceptedAccess() []apiv3.AcceptedAccess {
	return slices.Concat(
		contract.KeyInEnvironment(slices.Collect(maps.Keys(providerEnvVars))),
		contract.ToolManaged("openrouter", apiv3.AccessModeAPIKey),
		contract.ToolManaged("local", apiv3.AccessModeLocal),
		contract.ToolManaged("opencode", apiv3.AccessModeKeyless, apiv3.AccessModeAPIKey),
		contract.ToolManaged("kilo", apiv3.AccessModeAPIKey, apiv3.AccessModeKeyless),
		contract.ToolManaged("requesty", apiv3.AccessModeAPIKey, apiv3.AccessModeKeyless),
	)
}
