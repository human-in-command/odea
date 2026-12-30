package apiv3

import "slices"

type AccessMode string

const (
	AccessModeLogin   AccessMode = "login"
	AccessModeAPIKey  AccessMode = "api_key"
	AccessModeLocal   AccessMode = "local"
	AccessModeKeyless AccessMode = "keyless"
)

func AllAccessModes() []AccessMode {
	return []AccessMode{
		AccessModeLogin,
		AccessModeAPIKey,
		AccessModeLocal,
		AccessModeKeyless,
	}
}

func (mode AccessMode) Valid() bool { return slices.Contains(AllAccessModes(), mode) }
