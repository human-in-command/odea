package domain

import "strings"

type InstallationSetting string

const (
	InstallationSettingPublicURL   InstallationSetting = "public_url"
	InstallationSettingPasskeyRPID InstallationSetting = "passkey_rp_id"
	InstallationSettingTimezone    InstallationSetting = "timezone"
	InstallationSettingSecretKey   InstallationSetting = "secret_key"
)

type InstallationSettingsState struct {
	PublicURL        string
	PasskeyRPID      string
	TimezoneExplicit bool
	SecretKeyState   ContentKeyState
}

func MissingInstallationSettings(state InstallationSettingsState) []InstallationSetting {
	var missing []InstallationSetting
	if strings.TrimSpace(state.PublicURL) == "" {
		missing = append(missing, InstallationSettingPublicURL)
	}
	if strings.TrimSpace(state.PasskeyRPID) == "" {
		missing = append(missing, InstallationSettingPasskeyRPID)
	}
	if !state.TimezoneExplicit {
		missing = append(missing, InstallationSettingTimezone)
	}
	if state.SecretKeyState != ContentKeyLasting {
		missing = append(missing, InstallationSettingSecretKey)
	}
	return missing
}
