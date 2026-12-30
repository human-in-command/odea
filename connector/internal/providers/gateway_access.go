package providers

import "odea/shared/apiv3"

func gatewayAccessMode(token string) apiv3.AccessMode {
	if token == "" {
		return apiv3.AccessModeKeyless
	}
	return apiv3.AccessModeAPIKey
}
