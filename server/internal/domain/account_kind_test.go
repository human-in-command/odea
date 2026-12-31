package domain

import (
	"testing"
	"time"

	"odea/shared/apiv3"
)

func TestAccountKindAreas(t *testing.T) {
	t.Parallel()
	open := map[AccountArea]bool{
		AccountAreaWork:           false,
		AccountAreaAdministration: true,
		AccountAreaOwnAccount:     true,
		AccountAreaOrganizations:  true,
		"not_an_area":             false,
	}
	for area, want := range open {
		refusal := AccountKindAdministration.AreaRefusal(area)
		if AccountKindAdministration.Opens(area) != want || (refusal == nil) != want {
			t.Errorf("administration opens %q: want %v, refusal %v", area, want, refusal)
		}
		if !AccountKindPerson.Opens(area) || AccountKindPerson.AreaRefusal(area) != nil {
			t.Errorf("a person must open %q", area)
		}
	}
	refusal := AccountKindAdministration.AreaRefusal(AccountAreaWork)
	if refusal.HTTPStatus() != 403 || refusal.Code != apiv3.CodeAdministrationAccount || refusal.Why == "" || refusal.WhatToDo == "" {
		t.Errorf("refusal = %+v", refusal)
	}
}

func TestAccountKindSessionAndVisibility(t *testing.T) {
	t.Parallel()
	if got := AccountKindAdministration.SessionTTL(); got != 12*time.Hour {
		t.Errorf("administration session = %v, want 12h", got)
	}
	if got := AccountKindPerson.SessionTTL(); got != 30*24*time.Hour {
		t.Errorf("personal session = %v, want 30 days", got)
	}
	if AccountKindAdministration.KnownToOthers() || !AccountKindPerson.KnownToOthers() {
		t.Error("only a person is known to others")
	}
	if AccountKindPerson.EmailRefusal() != nil {
		t.Error("a person can hold an e-mail address")
	}
	emailRefusal := AccountKindAdministration.EmailRefusal()
	if emailRefusal == nil || emailRefusal.HTTPStatus() != 403 || emailRefusal.Code != apiv3.CodeAdministrationAccount || emailRefusal.Why == "" || emailRefusal.WhatToDo == "" {
		t.Errorf("email refusal = %+v", emailRefusal)
	}
}

func TestAdministrationAccountCreationAndWhoCountsAsAdministrator(t *testing.T) {
	t.Parallel()
	admin := AccountStanding{UserID: 1, PlatformAdmin: true, State: OrgAccountStateActive}
	if refusal := PlanAdministrationAccountCreation(admin); refusal != nil {
		t.Errorf("an active administrator = %v", refusal)
	}
	if PlanAdministrationAccountCreation(AccountStanding{UserID: 2, State: OrgAccountStateActive}) == nil {
		t.Error("a member must not create an administration account")
	}
	unopened := admin
	unopened.UserID, unopened.AwaitsFirstCode = 3, true
	_, _, err := PlanAccountStateChange(AccountStateRequest{
		ActorUserID: 3, TargetUserID: 1, Next: OrgAccountStateSuspended, Confirmed: true,
	}, []AccountStanding{admin, unopened})
	if err == nil {
		t.Error("an administrator nobody can sign in as must not count")
	}
}
