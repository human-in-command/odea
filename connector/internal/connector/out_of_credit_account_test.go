package connector

import (
	"testing"
	"time"

	"odea/connector/internal/contract"
)

func TestOutOfCreditIsDeduplicatedByAccount(t *testing.T) {
	sent := make(chan string, 4)
	c := &Connector{URL: "http://127.0.0.1:0", token: "test", Journal: func(line string) { sent <- line }}
	for _, event := range []contract.OutOfCreditEvent{
		{Provider: "openrouter", ToolAccountID: 1},
		{Provider: "openrouter", ToolAccountID: 2},
		{Provider: "openrouter", ToolAccountID: 1},
		{Provider: "openrouter"},
	} {
		c.ReportOutOfCreditEvent(event)
	}
	for range 3 {
		select {
		case <-sent:
		case <-time.After(5 * time.Second):
			t.Fatal("a report is still being sent")
		}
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
