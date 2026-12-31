package domain

import "odea/shared/apiv3"

type AdministratorWithdrawal struct {
	ActorUserID  int64
	ActorKind    AccountKind
	TargetUserID int64
}

func PlanAdministratorWithdrawal(request AdministratorWithdrawal, accounts []AccountStanding) (target AccountStanding, changed bool, err error) {
	actorMay := false
	otherUsableAdmins := 0
	for _, account := range accounts {
		usable := account.PlatformAdmin && account.State == OrgAccountStateActive && !account.AwaitsFirstCode
		if account.UserID == request.ActorUserID {
			actorMay = usable && request.ActorKind == AccountKindAdministration
		}
		if account.UserID == request.TargetUserID {
			target = account
		} else if usable {
			otherUsableAdmins++
		}
	}
	switch {
	case !actorMay:
		return AccountStanding{}, false, Forbidden(
			apiv3.CodeNotPlatformAdmin,
			"Only an administration account withdraws the administration right.",
			"Sign in with an administration account and retry.",
		)
	case target.UserID == 0:
		return AccountStanding{}, false, NotFound(
			apiv3.CodeUnknownAccount,
			"This account does not exist.",
			"Reload the list of accounts.",
		)
	case target.Kind == AccountKindAdministration:
		return AccountStanding{}, false, Conflict(
			apiv3.CodeAdministrationAccount,
			"An administration account keeps the right: it exists only to administer.",
			"Suspend the account instead.",
		)
	case !target.PlatformAdmin:
		return target, false, nil
	case otherUsableAdmins == 0:
		return AccountStanding{}, false, Conflict(
			apiv3.CodeLastAdmin,
			"This is the last active account holding the administration right.",
			"Keep another administrator account active first.",
		)
	}
	return target, true, nil
}
