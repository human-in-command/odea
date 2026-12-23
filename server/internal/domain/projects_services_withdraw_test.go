package domain

import "testing"

func TestCheckServiceWithdrawAction(t *testing.T) {
	for _, action := range []string{"withdraw", " Withdraw "} {
		if ref := CheckServiceWithdrawAction(action); ref != nil {
			t.Errorf("%q refused: %v", action, ref)
		}
	}
	for _, action := range []string{"", "publish", "update_audience"} {
		if CheckServiceWithdrawAction(action) == nil {
			t.Errorf("%q must be refused", action)
		}
	}
}
