package connector

import (
	"path/filepath"
	"slices"
	"testing"
	"time"

	"odea/connector/internal/update"
)

func ledgerConnector(path string, now *time.Time) *Connector {
	c := &Connector{Journal: func(string) {}}
	c.toolClock = toolClock{
		now:   func() time.Time { return *now },
		sleep: func(d time.Duration) { *now = now.Add(d) },
	}
	c.SetActionsFile(path)
	return c
}

func TestUpdateWaitsForAnActionInProgress(t *testing.T) {
	now := time.Unix(0, 0)
	c := ledgerConnector(filepath.Join(t.TempDir(), "actions.json"), &now)
	c.beginPoll()
	c.endPoll([]decodedAction{{idStr: "7", typ: CapLaunch}})
	c.CloseIntake()

	waits := 0
	timedOut := update.AwaitTurns(c.ActionsInFlight, update.MaxTurnsWait, update.TurnsWaitStep,
		func(time.Duration) { waits++; c.finishAction("7") }, nil)

	if timedOut || waits != 1 {
		t.Fatalf("timedOut = %v, waits = %d", timedOut, waits)
	}
}

func TestClosedIntakeTakesNoActionUntilReopenedOrExpired(t *testing.T) {
	now := time.Unix(0, 0)
	c := ledgerConnector("", &now)
	c.CloseIntake()
	if c.beginPoll() {
		t.Fatal("polled while closed")
	}
	c.OpenIntake()
	if !c.beginPoll() {
		t.Fatal("no poll after reopening")
	}
	c.CloseIntake()
	if got := c.ActionsInFlight(); !slices.Equal(got, []string{"action poll"}) {
		t.Fatalf("poll in flight not awaited: %v", got)
	}
	c.endPoll(nil)
	now = now.Add(intakeClosure)
	if !c.beginPoll() {
		t.Fatal("closure never expires")
	}
}

func TestActionLeftOpenIsReportedFailedOnce(t *testing.T) {
	now := time.Unix(0, 0)
	path := filepath.Join(t.TempDir(), "actions.json")
	ledgerConnector(path, &now).endPoll([]decodedAction{{idStr: "7", typ: CapLaunch}})

	var got []string
	report := func(id string, res *ActionResult) { got = append(got, id+" "+res.Status) }
	ledgerConnector(path, &now).reportInterrupted(report)
	ledgerConnector(path, &now).reportInterrupted(report)

	if !slices.Equal(got, []string{"7 failed"}) {
		t.Fatalf("reports = %v", got)
	}
}

func TestKnownResultIsReportedAsItWas(t *testing.T) {
	now := time.Unix(0, 0)
	path := filepath.Join(t.TempDir(), "actions.json")
	c := ledgerConnector(path, &now)
	c.endPoll([]decodedAction{{idStr: "7", typ: CapLaunch}})
	c.settleAction("7", result("done", "job x"))

	var got []string
	ledgerConnector(path, &now).reportInterrupted(func(id string, res *ActionResult) { got = append(got, id+" "+res.Status) })

	if !slices.Equal(got, []string{"7 done"}) {
		t.Fatalf("reports = %v", got)
	}
}
