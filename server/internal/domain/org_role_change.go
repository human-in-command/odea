package domain

import "odea/shared/apiv3"

type OrgRole string

const (
	OrgRoleOwner  OrgRole = "owner"
	OrgRoleAdmin  OrgRole = "admin"
	OrgRoleMember OrgRole = "member"
	OrgRoleGuest  OrgRole = "guest"
)

func AllOrgRoles() []OrgRole {
	return []OrgRole{OrgRoleOwner, OrgRoleAdmin, OrgRoleMember, OrgRoleGuest}
}

func (r OrgRole) Valid() bool { return inList(r, AllOrgRoles()) }

func DecideOrgRoleChange(actor, current, next OrgRole, ownerCount int) *Refusal {
	if actor != OrgRoleOwner && actor != OrgRoleAdmin {
		return Forbidden(
			apiv3.CodeNotOrganizationAdmin,
			"This action requires an organization admin.",
			"Ask an owner or admin of the organization.",
		)
	}
	if actor == OrgRoleAdmin && (current == OrgRoleOwner || next == OrgRoleOwner) {
		return Forbidden(
			apiv3.CodeRoleTooHigh,
			"An admin cannot grant or remove the owner role.",
			"Ask an owner of the organization.",
		)
	}
	if current == OrgRoleOwner && next != OrgRoleOwner && ownerCount <= 1 {
		return Conflict(
			apiv3.CodeLastOwner,
			"This is the last owner of the organization.",
			"Invite another owner first.",
		)
	}
	return nil
}
