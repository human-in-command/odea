package domain

import "odea/shared/apiv3"

type AccountStateRequest struct {
	ActorUserID  int64
	TargetUserID int64
	Next         OrgAccountState
	Confirmed    bool
}

func PlanAccountStateChange(request AccountStateRequest, accounts []AccountStanding) (target AccountStanding, changed bool, err error) {
	if !request.Next.Valid() {
		return AccountStanding{}, false, InvalidInput(
			apiv3.CodeInvalidField,
			"Unknown account state.",
			"Send active or suspended.",
		)
	}
	suspending := request.Next == OrgAccountStateSuspended
	if suspending && request.TargetUserID == request.ActorUserID {
		return AccountStanding{}, false, Conflict(
			apiv3.CodeSelf,
			"You cannot suspend your own account.",
			"Ask another platform administrator.",
		)
	}
	otherActiveAdmins := 0
	for _, account := range accounts {
		if account.UserID == request.TargetUserID {
			target = account
		} else if account.PlatformAdmin && account.State == OrgAccountStateActive && !account.AwaitsFirstCode {
			otherActiveAdmins++
		}
	}
	if target.UserID == 0 {
		return AccountStanding{}, false, NotFound(
			apiv3.CodeUnknownAccount,
			"This account does not exist.",
			"Reload the list of accounts.",
		)
	}
	changed = target.State != request.Next
	if !changed || !suspending {
		return target, changed, nil
	}
	if target.PlatformAdmin && otherActiveAdmins == 0 {
		return AccountStanding{}, false, Conflict(
			apiv3.CodeLastAdmin,
			"This is the last active platform administrator.",
			"Keep another administrator account active first.",
		)
	}
	if !request.Confirmed {
		return AccountStanding{}, false, Conflict(
			apiv3.CodeConfirmationRequired,
			"Suspending signs the account out and refuses its machines and agents. Agent programs already running on its machines are not stopped.",
			"Send confirm: true to suspend the account.",
		)
	}
	return target, changed, nil
}
