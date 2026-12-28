package zcode

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"odea/connector/internal/machine"
)

func TestZCodePlanUsesWiredTimeZone(t *testing.T) {
	newYork, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	var logs []string
	tool := New(machine.LocalePath(), nil, func(s string) { logs = append(logs, s) })
	tool.stateDir = t.TempDir()
	tool.WireTimeZone(func() *time.Location { return newYork })

	china, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		china = chinaZone
	}
	futureChina := time.Now().In(china).Add(2 * time.Hour).Truncate(time.Second)
	out := fmt.Sprintf("ProviderBusinessError: [1308][Usage limit reached for 5 hour. Your limit will reset at %s][req1]",
		futureChina.Format("2006-01-02 15:04:05"))
	if !tool.observePlan(out) {
		t.Fatal("expected observePlan to detect exhausted plan")
	}
	if len(logs) == 0 {
		t.Fatal("expected journal log entry")
	}
	when := futureChina.In(newYork)
	wantTime := when.Format("15:04")
	if when.Format("2006-01-02") != time.Now().In(newYork).Format("2006-01-02") {
		wantTime = when.Format("02/01 15:04")
	}
	want := fmt.Sprintf("%s (%s)", wantTime, newYork.String())
	if !strings.Contains(logs[0], want) {
		t.Fatalf("journal log = %q, want substring %q", logs[0], want)
	}
}
