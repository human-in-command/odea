package domain

import "testing"

func TestDecideOrgRoleChangeGrid(t *testing.T) {
	t.Parallel()
	const (
		ok            = ""
		rth           = "role_too_high"
		lastOwnerCode = "last_owner"
		nom           = "not_organization_admin"
	)
	roles := []OrgRole{OrgRoleOwner, OrgRoleAdmin, OrgRoleMember, OrgRoleGuest}
	allOK := [4][4]string{
		{ok, ok, ok, ok},
		{ok, ok, ok, ok},
		{ok, ok, ok, ok},
		{ok, ok, ok, ok},
	}
	adminGrid := [4][4]string{
		{rth, rth, rth, rth},
		{rth, ok, ok, ok},
		{rth, ok, ok, ok},
		{rth, ok, ok, ok},
	}
	cases := []struct {
		name   string
		actor  OrgRole
		others int
		want   [4][4]string
	}{
		{"owner with another active owner", OrgRoleOwner, 1, allOK},
		{"owner while the last active owner", OrgRoleOwner, 0, [4][4]string{
			{ok, lastOwnerCode, lastOwnerCode, lastOwnerCode},
			{ok, ok, ok, ok},
			{ok, ok, ok, ok},
			{ok, ok, ok, ok},
		}},
		{"admin with another active owner", OrgRoleAdmin, 1, adminGrid},
		{"admin while the last active owner", OrgRoleAdmin, 0, adminGrid},
		{"member", OrgRoleMember, 1, [4][4]string{{nom, nom, nom, nom}, {nom, nom, nom, nom}, {nom, nom, nom, nom}, {nom, nom, nom, nom}}},
		{"guest", OrgRoleGuest, 1, [4][4]string{{nom, nom, nom, nom}, {nom, nom, nom, nom}, {nom, nom, nom, nom}, {nom, nom, nom, nom}}},
		{"no membership", "", 1, [4][4]string{{nom, nom, nom, nom}, {nom, nom, nom, nom}, {nom, nom, nom, nom}, {nom, nom, nom, nom}}},
	}
	for _, tc := range cases {
		for i, current := range roles {
			for j, next := range roles {
				got := ""
				if refusal := DecideOrgRoleChange(tc.actor, current, next, tc.others); refusal != nil {
					got = string(refusal.Code)
				}
				if got != tc.want[i][j] {
					t.Errorf("%s: %s -> %s = %q, want %q", tc.name, current, next, got, tc.want[i][j])
				}
			}
		}
	}
}

func TestDecideOrgRoleChangeRefusalStatuses(t *testing.T) {
	t.Parallel()
	if r := DecideOrgRoleChange(OrgRoleAdmin, OrgRoleMember, OrgRoleOwner, 1); r == nil || r.Status != statusForbidden {
		t.Fatalf("admin granting owner = %+v, want forbidden", r)
	}
	if r := DecideOrgRoleChange(OrgRoleOwner, OrgRoleOwner, OrgRoleMember, 0); r == nil || r.Status != statusConflict {
		t.Fatalf("last owner demotion = %+v, want conflict", r)
	}
}

func TestOrgRoleValid(t *testing.T) {
	t.Parallel()
	for _, role := range []OrgRole{OrgRoleOwner, OrgRoleAdmin, OrgRoleMember, OrgRoleGuest} {
		if !role.Valid() {
			t.Fatalf("%q should be valid", role)
		}
	}
	for _, role := range []OrgRole{"", "Owner", "viewer"} {
		if role.Valid() {
			t.Fatalf("%q should be invalid", role)
		}
	}
}

func TestPlatformAdminAuthorityAgainstEveryTargetRole(t *testing.T) {
	t.Parallel()
	memberships := append([]OrgRole{""}, AllOrgRoles()...)
	for _, membership := range memberships {
		authority := OrgStanding{Membership: membership, PlatformAdmin: true}.Authority()
		if refusal := DecideOrgManagement(authority); refusal != nil {
			t.Errorf("membership %q: management refused with %s", membership, refusal.Code)
		}
		for _, target := range AllOrgRoles() {
			if refusal := DecideOrgRoleReach(authority, target); refusal != nil {
				t.Errorf("membership %q: reaching %s refused with %s", membership, target, refusal.Code)
			}
			for _, next := range AllOrgRoles() {
				if refusal := DecideOrgRoleChange(authority, target, next, 1); refusal != nil {
					t.Errorf("membership %q: %s -> %s refused with %s", membership, target, next, refusal.Code)
				}
			}
			refusal := DecideOwnerLoss(target, 0)
			if (refusal != nil) != (target == OrgRoleOwner) {
				t.Errorf("membership %q: losing the last %s = %+v", membership, target, refusal)
			}
		}
	}
}

func TestOrgStandingWithoutPlatformRightKeepsTheMembership(t *testing.T) {
	t.Parallel()
	for _, membership := range append([]OrgRole{""}, AllOrgRoles()...) {
		if got := (OrgStanding{Membership: membership}).Authority(); got != membership {
			t.Errorf("authority of %q = %q", membership, got)
		}
	}
}
