package codex

import (
	"odea/connector/internal/contract"
	"odea/shared/apiv3"
)

var _ contract.AccessCapabilities = (*Codex)(nil)

func (*Codex) AcceptedAccess() []apiv3.AcceptedAccess {
	return append(contract.ToolManaged("openai", apiv3.AccessModeLogin), apiv3.AcceptedAccess{
		Provider: "openai", AccessMode: apiv3.AccessModeAPIKey, Delivery: apiv3.KeyDeliveryUnsupportedSharedDaemon,
	})
}
