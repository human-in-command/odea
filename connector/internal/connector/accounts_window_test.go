package connector

import (
	"encoding/json"
	"testing"

	"odea/connector/internal/contract"
)

func TestAccountQuotaWindowSendsAnUnknownShareAsNull(t *testing.T) {
	cases := []struct {
		in   contract.Window
		want string
	}{
		{contract.Window{Window: "week", ShareUnknown: true,
			StartsAt: "2026-12-22T00:00:00Z", ResetAt: "2026-12-29T00:00:00Z"},
			`{"scope":"","window":"week","utilization":null,` +
				`"resets_at":"2026-12-29T00:00:00Z","starts_at":"2026-12-22T00:00:00Z"}`},
		{contract.Window{Window: "5h"},
			`{"scope":"","window":"5h","utilization":0,"resets_at":null}`},
	}
	for _, c := range cases {
		got, err := json.Marshal(accountQuotaWindow(c.in))
		if err != nil || string(got) != c.want {
			t.Errorf("got %s, %v; want %s", got, err, c.want)
		}
	}
}

func TestAPlanNameOnlyShownDoesNotClassTheAccount(t *testing.T) {
	acc := contract.LocalAccount{Type: "subscription"}
	if got := readingBillingTier(acc, &contract.Quotas{Plan: "Free", PlanNameOnly: true}); got != "" {
		t.Errorf("shown name classed the account %q", got)
	}
	if got := readingBillingTier(acc, &contract.Quotas{Plan: "Free"}); got != "free" {
		t.Errorf("tier = %q, want free", got)
	}
}
