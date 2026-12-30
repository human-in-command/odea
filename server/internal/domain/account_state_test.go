package domain

import (
	"errors"
	"testing"

	"odea/shared/apiv3"
)

func TestPlanAccountStateChange(t *testing.T) {
	t.Parallel()
	accounts := []AccountStanding{
		{UserID: 1, PlatformAdmin: true, State: OrgAccountStateActive},
		{UserID: 2, PlatformAdmin: true, State: OrgAccountStateSuspended},
		{UserID: 3, State: OrgAccountStateActive},
		{UserID: 4, State: OrgAccountStateSuspended},
	}
	suspend, activate := OrgAccountStateSuspended, OrgAccountStateActive
	for name, tc := range map[string]struct {
		request AccountStateRequest
		changed bool
		code    apiv3.RefusalCode
	}{
		"suspend":           {AccountStateRequest{1, 3, suspend, true}, true, ""},
		"reactivate":        {AccountStateRequest{1, 4, activate, false}, true, ""},
		"already suspended": {AccountStateRequest{1, 4, suspend, false}, false, ""},
		"self":              {AccountStateRequest{1, 1, suspend, true}, false, apiv3.CodeSelf},
		"last admin":        {AccountStateRequest{2, 1, suspend, true}, false, apiv3.CodeLastAdmin},
		"unconfirmed":       {AccountStateRequest{1, 3, suspend, false}, false, apiv3.CodeConfirmationRequired},
		"unknown account":   {AccountStateRequest{1, 9, suspend, true}, false, apiv3.CodeUnknownAccount},
		"unknown state":     {AccountStateRequest{1, 3, "gone", true}, false, apiv3.CodeInvalidField},
	} {
		_, changed, err := PlanAccountStateChange(tc.request, accounts)
		var refusal *Refusal
		var code apiv3.RefusalCode
		if errors.As(err, &refusal) {
			code = refusal.Code
		}
		if code != tc.code || (err == nil) != (tc.code == "") || changed != tc.changed {
			t.Errorf("%s: changed = %v, error = %v", name, changed, err)
		}
	}
}
