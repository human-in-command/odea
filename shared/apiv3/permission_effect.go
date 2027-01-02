package apiv3

import "slices"

type PermissionEffect string

const (
	PermissionFollowed      PermissionEffect = "followed"
	PermissionWritesLimited PermissionEffect = "writes_limited"
	PermissionIgnored       PermissionEffect = "ignored"
	PermissionRefused       PermissionEffect = "refused"
)

func AllPermissionEffects() []PermissionEffect {
	return []PermissionEffect{PermissionFollowed, PermissionWritesLimited, PermissionIgnored, PermissionRefused}
}

func (e PermissionEffect) Unfollowed() PermissionEffect {
	if e == PermissionFollowed || !slices.Contains(AllPermissionEffects(), e) {
		return ""
	}
	return e
}
