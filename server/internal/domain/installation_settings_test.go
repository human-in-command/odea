package domain

import (
	"slices"
	"testing"
)

func TestMissingInstallationSettings(t *testing.T) {
	complete := InstallationSettingsState{
		PublicURL:        "https://odea.example.com",
		PasskeyRPID:      "odea.example.com",
		TimezoneExplicit: true,
		SecretKeyState:   ContentKeyLasting,
	}

	cases := []struct {
		name  string
		state InstallationSettingsState
		want  []InstallationSetting
	}{
		{
			name:  "all configured",
			state: complete,
			want:  nil,
		},
		{
			name:  "all missing",
			state: InstallationSettingsState{},
			want: []InstallationSetting{
				InstallationSettingPublicURL,
				InstallationSettingPasskeyRPID,
				InstallationSettingTimezone,
				InstallationSettingSecretKey,
			},
		},
		{
			name: "whitespace public url and passkey rp id count as missing",
			state: InstallationSettingsState{
				PublicURL:        "   ",
				PasskeyRPID:      "\t",
				TimezoneExplicit: true,
				SecretKeyState:   ContentKeyLasting,
			},
			want: []InstallationSetting{
				InstallationSettingPublicURL,
				InstallationSettingPasskeyRPID,
			},
		},
		{
			name: "default timezone counts as missing",
			state: InstallationSettingsState{
				PublicURL:        "https://odea.example.com",
				PasskeyRPID:      "odea.example.com",
				TimezoneExplicit: false,
				SecretKeyState:   ContentKeyLasting,
			},
			want: []InstallationSetting{InstallationSettingTimezone},
		},
		{
			name: "ephemeral secret key counts as missing",
			state: InstallationSettingsState{
				PublicURL:        "https://odea.example.com",
				PasskeyRPID:      "odea.example.com",
				TimezoneExplicit: true,
				SecretKeyState:   ContentKeyEphemeral,
			},
			want: []InstallationSetting{InstallationSettingSecretKey},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := MissingInstallationSettings(tc.state)
			if !slices.Equal(got, tc.want) {
				t.Fatalf("MissingInstallationSettings() = %v, want %v", got, tc.want)
			}
		})
	}
}
