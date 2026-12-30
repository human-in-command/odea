package domain

import "odea/shared/apiv3"

type AccessMode = apiv3.AccessMode

const (
	AccessModeLogin   = apiv3.AccessModeLogin
	AccessModeAPIKey  = apiv3.AccessModeAPIKey
	AccessModeLocal   = apiv3.AccessModeLocal
	AccessModeKeyless = apiv3.AccessModeKeyless
)

func AllAccessModes() []AccessMode { return apiv3.AllAccessModes() }
