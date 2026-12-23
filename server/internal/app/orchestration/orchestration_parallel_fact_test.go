package orchestration

import (
	"encoding/json"
	"testing"

	"odea/server/internal/domain"
)

func TestParallelAccountsOfItemReadsTheConnectorFact(t *testing.T) {
	cases := []struct {
		name string
		caps map[string]json.RawMessage
		want domain.ParallelAccountsFact
	}{
		{"declared yes", map[string]json.RawMessage{"parallel_accounts": json.RawMessage("true")}, domain.ParallelAccountsYes},
		{"declared no", map[string]json.RawMessage{"parallel_accounts": json.RawMessage("false")}, domain.ParallelAccountsNo},
		{"connector does not say", map[string]json.RawMessage{"present": json.RawMessage(`{}`)}, domain.ParallelAccountsUnknown},
		{"no capabilities", nil, domain.ParallelAccountsUnknown},
	}
	for _, tc := range cases {
		if got := parallelAccountsOfItem(InstallationItemInput{Capabilities: tc.caps}); got != tc.want {
			t.Errorf("%s = %q, want %q", tc.name, got, tc.want)
		}
	}
}
