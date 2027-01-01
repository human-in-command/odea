package domain

import (
	"strings"
	"time"
)

type InstallationSetting string

const (
	InstallationSettingPublicURL   InstallationSetting = "public_url"
	InstallationSettingPasskeyRPID InstallationSetting = "passkey_rp_id"
	InstallationSettingTimezone    InstallationSetting = "timezone"
	InstallationSettingSecretKey   InstallationSetting = "secret_key"
)

type InstallationSettingsState struct {
	PublicURL      string
	PasskeyRPID    string
	Location       *time.Location
	SecretKeyState ContentKeyState
}

func MissingInstallationSettings(state InstallationSettingsState) []InstallationSetting {
	var missing []InstallationSetting
	if strings.TrimSpace(state.PublicURL) == "" {
		missing = append(missing, InstallationSettingPublicURL)
	}
	if strings.TrimSpace(state.PasskeyRPID) == "" {
		missing = append(missing, InstallationSettingPasskeyRPID)
	}
	if LocationOrUTC(state.Location).String() == "UTC" {
		missing = append(missing, InstallationSettingTimezone)
	}
	if state.SecretKeyState != ContentKeyLasting {
		missing = append(missing, InstallationSettingSecretKey)
	}
	return missing
}
