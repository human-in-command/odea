package machines

import (
	"encoding/json"
	"testing"

	"odea/shared/apiv3"
)

// TestEnrollWireBytes freezes the exact JSON bytes emitted by the four
// enrollment routes after moving their structs and closed lists to shared/apiv3.
func TestEnrollWireBytes(t *testing.T) {
	linked := "pc1"
	merged := "desk"
	cases := []struct {
		name string
		in   any
		want string
	}{
		{
			name: "enroll_machine",
			in: apiv3.EnrollResponse{
				UserCode: "ABC123", DeviceCode: "dev", Machine: "pc", Account: "alice",
				Kind: apiv3.EnrollmentKindMachine, Interval: 5, ExpiresIn: 600,
				Verification: "/api/v3/admin/enrollments/ABC123/approve",
			},
			want: `{"user_code":"ABC123","device_code":"dev","machine":"pc","account":"alice","kind":"machine","interval":5,"expires_in":600,"verification":"/api/v3/admin/enrollments/ABC123/approve"}`,
		},
		{
			name: "enroll_unknown_kind",
			in:   apiv3.EnrollResponse{Kind: apiv3.EnrollmentKind("legacy")},
			want: `{"user_code":"","device_code":"","machine":"","account":"","kind":"legacy","interval":0,"expires_in":0,"verification":""}`,
		},
		{
			name: "enroll_token",
			in: apiv3.EnrollTokenResponse{
				Token: "agora2-x", Machine: "pc", Kind: apiv3.EnrollmentKindApplication, Replaced: true,
			},
			want: `{"token":"agora2-x","machine":"pc","kind":"application","replaced":true}`,
		},
		{
			name: "installation_enroll",
			in: apiv3.InstallationEnrollResponse{
				Token: "agora2-y", Machine: "pc", Kind: apiv3.EnrollmentKindMachine, Replaced: false, PublicationKey: "pk",
			},
			want: `{"token":"agora2-y","machine":"pc","kind":"machine","replaced":false,"publication_key":"pk"}`,
		},
		{
			name: "verify_free",
			in:   apiv3.InstallationVerifyResponse{State: apiv3.EnrollRepoStateFree},
			want: `{"state":"free"}`,
		},
		{
			name: "verify_exists",
			in:   apiv3.InstallationVerifyResponse{State: apiv3.EnrollRepoStateExists},
			want: `{"state":"exists"}`,
		},
		{
			name: "verify_linked",
			in:   apiv3.InstallationVerifyResponse{State: apiv3.EnrollRepoStateLinked, Linked: &linked},
			want: `{"state":"linked","linked":"pc1"}`,
		},
		{
			name: "verify_retired",
			in:   apiv3.InstallationVerifyResponse{State: apiv3.EnrollRepoStateRetired, MergedInto: &merged},
			want: `{"state":"retired","merged_into":"desk"}`,
		},
		{
			name: "verify_retired_no_target",
			in:   apiv3.InstallationVerifyResponse{State: apiv3.EnrollRepoStateRetired},
			want: `{"state":"retired"}`,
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
