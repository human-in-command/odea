package httpapi

import (
	"encoding/json"
	"testing"

	"odea/shared/apiv3"
)

// TestOnboardingVersionsWireBytes freezes the bytes of the update manifest the
// connector reads: moving the struct to shared/apiv3 must not change them.
func TestOnboardingVersionsWireBytes(t *testing.T) {
	key := "a2V5"
	machines := []string{"host"}
	cases := []struct {
		name string
		in   apiv3.OnboardingVersions
		want string
	}{
		{
			name: "minimal",
			in: apiv3.OnboardingVersions{Format: 1, Version: "1.2.3", PublishedAt: "2026-12-20T10:00:00Z", KeyID: "abc",
				Targets: map[string]apiv3.OnboardingTarget{}},
			want: `{"format":1,"version":"1.2.3","published_at":"2026-12-20T10:00:00Z","key_id":"abc","targets":{}}`,
		},
		{
			name: "full",
			in: apiv3.OnboardingVersions{Format: 1, Version: "1.2.3", PublishedAt: "2026-12-20T10:00:00Z", KeyID: "abc",
				PublicKey: &key, Machines: &machines,
				Targets: map[string]apiv3.OnboardingTarget{"linux-amd64": {URL: "https://x/b", SHA256: "ff", Size: 7, Signature: "sig"}}},
			want: `{"format":1,"version":"1.2.3","published_at":"2026-12-20T10:00:00Z","key_id":"abc","public_key":"a2V5","machines":["host"],"targets":{"linux-amd64":{"url":"https://x/b","sha256":"ff","size":7,"signature":"sig"}}}`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := json.Marshal(tc.in)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tc.want {
				t.Fatalf("bytes changed:\n got %s\nwant %s", got, tc.want)
			}
		})
	}
}
