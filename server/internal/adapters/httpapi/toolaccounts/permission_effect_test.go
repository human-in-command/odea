package toolaccounts

import (
	"testing"

	"odea/shared/apiv3"
)

func TestOnlyAnUnfollowedPermissionEffectIsStored(t *testing.T) {
	for declared, want := range map[apiv3.PermissionEffect]string{"": "", apiv3.PermissionFollowed: "", "made_up": "",
		apiv3.PermissionIgnored: `"ignored"`, apiv3.PermissionRefused: `"refused"`, apiv3.PermissionWritesLimited: `"writes_limited"`} {
		caps, err := withPermissionEffect(nil, declared)
		if err != nil || string(caps["permission_effect"]) != want {
			t.Errorf("%q: stored %s (%v), want %s", declared, caps["permission_effect"], err, want)
		}
	}
}
