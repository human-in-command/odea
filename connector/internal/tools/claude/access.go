package claude

import (
	"odea/connector/internal/contract"
	"odea/shared/apiv3"
)

var _ contract.AccessCapabilities = (*Claude)(nil)

func (*Claude) AcceptedAccess() []apiv3.AcceptedAccess {
	return append(contract.ToolManaged("anthropic", apiv3.AccessModeLogin), apiv3.AcceptedAccess{
		Provider: "anthropic", AccessMode: apiv3.AccessModeAPIKey, Delivery: apiv3.KeyDeliveryUnsupportedSharedDaemon,
	})
}

var _ contract.AccessCapabilities = (*Desktop)(nil)

func (*Desktop) AcceptedAccess() []apiv3.AcceptedAccess {
	return []apiv3.AcceptedAccess{}
}
