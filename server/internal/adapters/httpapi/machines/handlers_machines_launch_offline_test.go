package machines

import (
	"testing"
	"time"

	machinesapp "odea/server/internal/app/machines"
	machinesports "odea/server/internal/ports/machines"
	"odea/shared/apiv3"
)

type fixedLaunchClock struct{ now time.Time }

func (c fixedLaunchClock) Now() time.Time { return c.now }

func TestLaunchOfferSaysSilentMachineOfflineWhenRulesFailed(t *testing.T) {
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	silentSince := now.Add(-48 * time.Hour)
	handler := &Handler{deps: Deps{Clock: fixedLaunchClock{now: now}}}
	facts := machinesapp.MachineOverviewDetail{
		TokenActivity: machinesports.MachineTokenActivityRow{LastUsedAt: &silentSince},
	}
	if !handler.launchMachineOffline(facts, true) {
		t.Fatal("a silent machine whose rules were not read is not said offline in the launch offer")
	}
	failed := facts
	failed.Unread = []apiv3.UnreadPart{apiv3.UnreadPartInstallations}
	if handler.launchMachineOffline(failed, true) {
		t.Fatal("a machine whose installations could not be read is said offline")
	}
}
