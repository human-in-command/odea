package pi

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
	)
}
