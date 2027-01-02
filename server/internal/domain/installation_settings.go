package domain

import "strings"

type InstallationSetting string

const (
	InstallationSettingPublicURL   InstallationSetting = "public_url"
	InstallationSettingPasskeyRPID InstallationSetting = "passkey_rp_id"
	InstallationSettingTimezone    InstallationSetting = "timezone"
	InstallationSettingSecretKey   InstallationSetting = "secret_key"
)

func MissingInstallationSettings(
	publicURL, passkeyRPID string,
	timezoneExplicit bool,
	secretKeyState ContentKeyState,
) []InstallationSetting {
	var missing []InstallationSetting
	if strings.TrimSpace(publicURL) == "" {
		missing = append(missing, InstallationSettingPublicURL)
	}
	if strings.TrimSpace(passkeyRPID) == "" {
		missing = append(missing, InstallationSettingPasskeyRPID)
	}
	if !timezoneExplicit {
		missing = append(missing, InstallationSettingTimezone)
	}
	if secretKeyState != ContentKeyLasting {
		missing = append(missing, InstallationSettingSecretKey)
	}
	return missing
}
