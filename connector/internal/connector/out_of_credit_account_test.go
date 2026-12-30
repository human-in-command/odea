package connector

import (
	"testing"

	"odea/connector/internal/contract"
)

func TestOutOfCreditIsDeduplicatedByAccount(t *testing.T) {
	c := &Connector{URL: "http://127.0.0.1:0", token: "test", Journal: func(string) {}}
	for _, event := range []contract.OutOfCreditEvent{
		{Provider: "openrouter", ToolAccountID: 1},
		{Provider: "openrouter", ToolAccountID: 2},
		{Provider: "openrouter", ToolAccountID: 1},
		{Provider: "openrouter"},
	} {
		c.ReportOutOfCreditEvent(event)
	}
	for _, key := range []string{"account:1|", "account:2|", "openrouter|"} {
		if _, ok := c.reportedPlans[key]; !ok {
			t.Errorf("no report under %q: %v", key, c.reportedPlans)
		}
	}
	if len(c.reportedPlans) != 3 {
		t.Fatalf("reports = %v", c.reportedPlans)
	}
}
