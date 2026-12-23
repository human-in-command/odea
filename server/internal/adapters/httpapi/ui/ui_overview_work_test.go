package ui

import (
	"reflect"
	"testing"
	"time"

	"odea/server/internal/domain"
)

// openRow is a visible open session row.
func openRow(id int64, code string) overviewSessRow {
	return overviewSessRow{id: id, code: code}
}

// endedRow is a visible session row that has ended.
func endedRow(id int64, code string) overviewSessRow {
	ended := time.Date(2026, 12, 22, 19, 0, 0, 0, time.UTC)
	return overviewSessRow{id: id, code: code, endedAt: &ended}
}

// launcherOf returns the launcher code shown for the chain head head, given the
// visible rows and the launcher graph the store would return.
func launcherOf(rows []overviewSessRow, g overviewLauncherGraph, head int64) string {
	ids := make([]int64, 0, len(rows))
	codeByID := make(map[int64]string, len(rows))
	for _, sr := range rows {
		ids = append(ids, sr.id)
		codeByID[sr.id] = sr.code
	}
	fold := domain.FoldChains(g.precedent, ids)
	return overviewLauncherByHead(rows, fold, g, codeByID, true)[head]
}

func TestLauncherAliveOrNotIsTheFirstListedOne(t *testing.T) {
	// CHEF(10) launches MID(20), which ended; MID launches DEV(2).
	rows := []overviewSessRow{openRow(2, "DEV"), endedRow(20, "MID"), openRow(10, "CHEF")}
	g := overviewLauncherGraph{spawn: map[int64]int64{2: 20, 20: 10}, precedent: map[int64]int64{}}
	codes := map[int64]string{2: "DEV", 20: "MID", 10: "CHEF"}
	fold := domain.FoldChains(g.precedent, []int64{2, 20, 10})
	if got := overviewLauncherByHead(rows, fold, g, codes, false)[2]; got != "MID" {
		t.Fatalf("launcher of DEV = %q, want the ended MID", got)
	}
}

func TestLauncherClimbsPastEndedLauncherAndItsLauncher(t *testing.T) {
	// CHEF(10) launches MID(20), which ended; MID launches DEV(2), which is open.
	rows := []overviewSessRow{openRow(2, "DEV"), endedRow(20, "MID"), openRow(10, "CHEF")}
	g := overviewLauncherGraph{
		spawn:     map[int64]int64{2: 20, 20: 10},
		precedent: map[int64]int64{},
	}
	if got := launcherOf(rows, g, 2); got != "CHEF" {
		t.Fatalf("launcher of DEV = %q, want CHEF through the ended MID", got)
	}
}

func TestLauncherFollowsRelaunchedLauncherOutsideWindow(t *testing.T) {
	// CHEF_ANCIEN(1) launched DEV(2), then CHEF_NOUVEAU(11) took over. Session 1 left
	// the window; its lineage root is shared with the visible head 11.
	rows := []overviewSessRow{openRow(2, "DEV"), openRow(11, "CHEF_NOUVEAU")}
	g := overviewLauncherGraph{
		spawn:     map[int64]int64{2: 1},
		precedent: map[int64]int64{11: 1},
	}
	if got := launcherOf(rows, g, 2); got != "CHEF_NOUVEAU" {
		t.Fatalf("launcher of DEV = %q, want CHEF_NOUVEAU", got)
	}
}

func TestLauncherIgnoresFailedSuccessor(t *testing.T) {
	// CHEF(10) is open. A successor 11 was created and never wrote: it is not visible
	// and not in the graph, so it must not replace CHEF as DEV's launcher.
	rows := []overviewSessRow{openRow(2, "DEV"), openRow(10, "CHEF")}
	g := overviewLauncherGraph{
		spawn:     map[int64]int64{2: 10},
		precedent: map[int64]int64{},
	}
	if got := launcherOf(rows, g, 2); got != "CHEF" {
		t.Fatalf("launcher of DEV = %q, want CHEF: a failed successor must not detach the team", got)
	}
}

func TestLauncherNeverSelfDesignated(t *testing.T) {
	rows := []overviewSessRow{openRow(2, "NEW")}
	g := overviewLauncherGraph{spawn: map[int64]int64{2: 2}, precedent: map[int64]int64{}}
	if got := launcherOf(rows, g, 2); got != "" {
		t.Fatalf("self-designated session got launcher %q, want none", got)
	}
}

func TestLauncherHiddenWhenEnded(t *testing.T) {
	rows := []overviewSessRow{openRow(2, "DEV"), endedRow(10, "CHEF")}
	g := overviewLauncherGraph{spawn: map[int64]int64{2: 10}, precedent: map[int64]int64{}}
	if got := launcherOf(rows, g, 2); got != "" {
		t.Fatalf("launcher = %q, want none: the launcher has ended", got)
	}
}

func TestChainMembersAndWorkIncludeInvisiblePredecessors(t *testing.T) {
	// Head 2 was relaunched from 1, which is not visible (ended without messages).
	rows := []overviewSessRow{openRow(2, "NEW")}
	precedent := map[int64]int64{2: 1}
	fold := domain.FoldChains(precedent, []int64{2})
	members := overviewChainMembers(rows, fold, precedent)
	if want := []int64{2, 1}; !reflect.DeepEqual(members[2], want) {
		t.Fatalf("chain members = %v, want %v", members[2], want)
	}
	if got := overviewWorkSessions([]int64{2}, precedent); !reflect.DeepEqual(got, []int64{2, 1}) {
		t.Fatalf("work sessions = %v, want the visible head and its predecessor", got)
	}
}
