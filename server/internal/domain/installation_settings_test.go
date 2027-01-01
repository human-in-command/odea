package domain

import (
	"slices"
	"testing"
)

func TestMissingInstallationSettings(t *testing.T) {
	cases := []struct {
		name             string
		publicURL        string
		passkeyRPID      string
		timezoneExplicit bool
		secretKeyState   ContentKeyState
		want             []InstallationSetting
	}{
		{
			name:             "all configured",
			publicURL:        "https://odea.example.com",
			passkeyRPID:      "odea.example.com",
			timezoneExplicit: true,
			secretKeyState:   ContentKeyLasting,
			want:             nil,
		},
		{
			name: "all missing",
			want: []InstallationSetting{
				InstallationSettingPublicURL,
				InstallationSettingPasskeyRPID,
				InstallationSettingTimezone,
				InstallationSettingSecretKey,
			},
		},
		{
			name:             "whitespace public url and passkey rp id count as missing",
			publicURL:        "   ",
			passkeyRPID:      "\t",
			timezoneExplicit: true,
			secretKeyState:   ContentKeyLasting,
			want: []InstallationSetting{
				InstallationSettingPublicURL,
				InstallationSettingPasskeyRPID,
			},
		},
		{
			name:             "default timezone counts as missing",
			publicURL:        "https://odea.example.com",
			passkeyRPID:      "odea.example.com",
			timezoneExplicit: false,
			secretKeyState:   ContentKeyLasting,
			want:             []InstallationSetting{InstallationSettingTimezone},
		},
		{
			name:             "ephemeral secret key counts as missing",
			publicURL:        "https://odea.example.com",
			passkeyRPID:      "odea.example.com",
			timezoneExplicit: true,
			secretKeyState:   ContentKeyEphemeral,
			want:             []InstallationSetting{InstallationSettingSecretKey},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := MissingInstallationSettings(tc.publicURL, tc.passkeyRPID, tc.timezoneExplicit, tc.secretKeyState)
			if !slices.Equal(got, tc.want) {
				t.Fatalf("MissingInstallationSettings() = %v, want %v", got, tc.want)
			}
		})
	}
}
