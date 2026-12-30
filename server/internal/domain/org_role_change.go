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

func (r OrgRole) Manages() bool { return r == OrgRoleOwner || r == OrgRoleAdmin }

func DecideOrgManagement(authority OrgRole) *Refusal {
	if authority.Manages() {
		return nil
	}
	return Forbidden(
		apiv3.CodeNotOrganizationAdmin,
		"This action requires an organization admin.",
		"Ask an owner or admin of the organization.",
	)
}

func DecideOrgRoleReach(authority, role OrgRole) *Refusal {
	if refusal := DecideOrgManagement(authority); refusal != nil {
		return refusal
	}
	if authority == OrgRoleAdmin && role == OrgRoleOwner {
		return Forbidden(
			apiv3.CodeRoleTooHigh,
			"An admin cannot grant or remove the owner role.",
			"Ask an owner of the organization.",
		)
	}
	return nil
}

func DecideOwnerLoss(current OrgRole, otherActiveOwners int) *Refusal {
	if current != OrgRoleOwner || otherActiveOwners > 0 {
		return nil
	}
	return Conflict(
		apiv3.CodeLastOwner,
		"This is the last owner of the organization.",
		"Invite another owner first.",
	)
}

func DecideOrgRoleChange(authority, current, next OrgRole, otherActiveOwners int) *Refusal {
	if refusal := DecideOrgRoleReach(authority, current); refusal != nil {
		return refusal
	}
	if refusal := DecideOrgRoleReach(authority, next); refusal != nil {
		return refusal
	}
	if next == OrgRoleOwner {
		return nil
	}
	return DecideOwnerLoss(current, otherActiveOwners)
}
