package ui

import (
	"testing"
	"time"

	"odea/server/internal/domain"
)

// launcherFixture builds the rows of a small window. Session 1 (code OLD, ended) was
// relaunched into session 2 (code NEW, open), which records itself as its own spawn
// parent; session 1 was launched by session 10 (code P). When successor is set, a
// session 11 with that code relaunches P, so P2 is the head of the launcher chain.
func launcherFixture(launcherOpen bool, successor string) map[int64]string {
	var pEnded *time.Time
	if !launcherOpen {
		t := time.Date(2026, 12, 22, 20, 0, 0, 0, time.UTC)
		pEnded = &t
	}
	oldEnded := time.Date(2026, 12, 22, 19, 0, 0, 0, time.UTC)
	parentOf := func(code string) *string { return &code }
	relaunch1, relaunch10 := int64(1), int64(10)

	rows := []overviewSessRow{
		{id: 1, code: "OLD", endedAt: &oldEnded, spawnParentCode: parentOf("P")},
		{id: 2, code: "NEW", relaunchOf: &relaunch1, spawnParentCode: parentOf("NEW")},
		{id: 10, code: "P", endedAt: pEnded},
	}
	if successor != "" {
		rows = append(rows, overviewSessRow{id: 11, code: successor, relaunchOf: &relaunch10})
	}

	sids := make([]int64, 0, len(rows))
	precedent := make(map[int64]int64)
	codeByID := make(map[int64]string)
	for _, sr := range rows {
		sids = append(sids, sr.id)
		codeByID[sr.id] = sr.code
		if sr.relaunchOf != nil {
			precedent[sr.id] = *sr.relaunchOf
		}
	}
	fold := domain.FoldChains(precedent, sids)
	return overviewLauncherByHead(rows, nil, precedent, fold, codeByID)
}

func TestOverviewLauncherSkipsSelfAndKeepsLiveAncestor(t *testing.T) {
	got := launcherFixture(true, "")
	if got[2] != "P" {
		t.Fatalf("launcher of NEW = %q, want P (never itself)", got[2])
	}
	if _, ok := got[1]; ok {
		t.Fatalf("OLD is not a chain head and must get no launcher entry")
	}
}

func TestOverviewLauncherEmptyWhenNoAncestorAlive(t *testing.T) {
	if code, ok := launcherFixture(false, "")[2]; ok {
		t.Fatalf("launcher of NEW = %q, want none: the launcher has ended", code)
	}
}

func TestOverviewLauncherMapsToCurrentHeadOfLauncherChain(t *testing.T) {
	// P is the predecessor of P2, the live head of the launcher chain: the screen needs
	// the head code, so the launcher shown is P2.
	if got := launcherFixture(true, "P2")[2]; got != "P2" {
		t.Fatalf("launcher of NEW = %q, want the current head P2", got)
	}
}
