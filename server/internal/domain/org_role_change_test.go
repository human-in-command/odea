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
		owners int
		want   [4][4]string
	}{
		{"owner with two owners", OrgRoleOwner, 2, allOK},
		{"owner while the last owner", OrgRoleOwner, 1, [4][4]string{
			{ok, lastOwnerCode, lastOwnerCode, lastOwnerCode},
			{ok, ok, ok, ok},
			{ok, ok, ok, ok},
			{ok, ok, ok, ok},
		}},
		{"admin with two owners", OrgRoleAdmin, 2, adminGrid},
		{"admin while the last owner", OrgRoleAdmin, 1, adminGrid},
		{"member", OrgRoleMember, 2, [4][4]string{{nom, nom, nom, nom}, {nom, nom, nom, nom}, {nom, nom, nom, nom}, {nom, nom, nom, nom}}},
		{"guest", OrgRoleGuest, 2, [4][4]string{{nom, nom, nom, nom}, {nom, nom, nom, nom}, {nom, nom, nom, nom}, {nom, nom, nom, nom}}},
		{"no membership", "", 2, [4][4]string{{nom, nom, nom, nom}, {nom, nom, nom, nom}, {nom, nom, nom, nom}, {nom, nom, nom, nom}}},
	}
	for _, tc := range cases {
		for i, current := range roles {
			for j, next := range roles {
				got := ""
				if refusal := DecideOrgRoleChange(tc.actor, current, next, tc.owners); refusal != nil {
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
	if r := DecideOrgRoleChange(OrgRoleAdmin, OrgRoleMember, OrgRoleOwner, 2); r == nil || r.Status != statusForbidden {
		t.Fatalf("admin granting owner = %+v, want forbidden", r)
	}
	if r := DecideOrgRoleChange(OrgRoleOwner, OrgRoleOwner, OrgRoleMember, 1); r == nil || r.Status != statusConflict {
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
