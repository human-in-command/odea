package gemini

import (
	"odea/connector/internal/contract"
	"odea/shared/apiv3"
)

var _ contract.AccessCapabilities = (*Agent)(nil)

func (*Agent) AcceptedAccess() []apiv3.AcceptedAccess {
	return append(contract.ToolManaged("google", apiv3.AccessModeLogin), apiv3.AcceptedAccess{
		Provider: "google", AccessMode: apiv3.AccessModeAPIKey, Delivery: apiv3.KeyDeliveryUnsupportedNoAPIKey,
	})
}
