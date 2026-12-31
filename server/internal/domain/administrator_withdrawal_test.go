package domain_test

import (
	"testing"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func TestWithdrawingTheAdministrationRight(t *testing.T) {
	t.Parallel()
	owner := domain.AccountStanding{UserID: 1, PlatformAdmin: true, Kind: domain.AccountKindPerson, State: domain.OrgAccountStateActive}
	desk := domain.AccountStanding{UserID: 2, PlatformAdmin: true, Kind: domain.AccountKindAdministration, State: domain.OrgAccountStateActive}
	member := domain.AccountStanding{UserID: 3, Kind: domain.AccountKindPerson, State: domain.OrgAccountStateActive}
	all := []domain.AccountStanding{owner, desk, member}
	ask := domain.AdministratorWithdrawal{ActorUserID: 2, ActorKind: domain.AccountKindAdministration, TargetUserID: 1}

	if _, changed, err := domain.PlanAdministratorWithdrawal(ask, all); err != nil || !changed {
		t.Errorf("from an administration account = %v, %v", changed, err)
	}
	again := ask
	again.TargetUserID = 3
	if _, changed, err := domain.PlanAdministratorWithdrawal(again, all); err != nil || changed {
		t.Errorf("an account without the right = %v, %v", changed, err)
	}
	fromPerson := ask
	fromPerson.ActorUserID, fromPerson.ActorKind, fromPerson.TargetUserID = 1, domain.AccountKindPerson, 2
	onDesk := ask
	onDesk.TargetUserID = 2
	unknown := ask
	unknown.TargetUserID = 9
	for name, tc := range map[string]struct {
		request  domain.AdministratorWithdrawal
		accounts []domain.AccountStanding
		want     apiv3.RefusalCode
	}{
		"from a personal account": {fromPerson, all, apiv3.CodeNotPlatformAdmin},
		"actor lost the right":    {ask, []domain.AccountStanding{owner}, apiv3.CodeNotPlatformAdmin},
		"administration target":   {onDesk, all, apiv3.CodeAdministrationAccount},
		"unknown target":          {unknown, all, apiv3.CodeUnknownAccount},
	} {
		if _, _, err := domain.PlanAdministratorWithdrawal(tc.request, tc.accounts); refusalCode(err) != tc.want {
			t.Errorf("%s: %v, want %s", name, err, tc.want)
		}
	}
}
