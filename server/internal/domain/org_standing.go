package domain

type OrgStanding struct {
	Membership    OrgRole
	PlatformAdmin bool
}

func (s OrgStanding) Authority() OrgRole {
	if s.PlatformAdmin {
		return OrgRoleOwner
	}
	return s.Membership
}
