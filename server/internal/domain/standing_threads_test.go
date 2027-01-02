package domain

import (
	"reflect"
	"testing"
	"time"
)

func TestSettleStandingThreads(t *testing.T) {
	linkedAt := time.Date(2027, 1, 2, 8, 0, 0, 0, time.UTC)
	plan := StructurePlan{
		Threads:   []PlanThread{{Key: "daily"}, {Key: "alerts"}},
		Templates: []PlanThread{{Key: "review"}},
	}
	known := []CrewThreadOrigin{
		{ThreadID: 1, Kind: StructureObjectThread, Key: "daily", IsKept: true},
		{ThreadID: 2, Kind: StructureObjectThread, Key: "gone", IsKept: true},
		{ThreadID: 3, Kind: StructureObjectThread, Key: "alerts"},
		{ThreadID: 4, Kind: StructureObjectTemplate, Key: "review"},
		{ThreadID: 5, Kind: StructureObjectThread, Key: "linked_gone", IsKept: true, LinkedAt: &linkedAt},
		{ThreadID: 6, Kind: StructureObjectThread, Key: "closed_gone", IsKept: true, IsClosed: true},
		{ThreadID: 7, Kind: StructureObjectTemplate, Key: "review", IsClosed: true},
	}
	change := plan.SettleStandingThreads(known)
	if len(change.Opened) != 1 || change.Opened[0].Key != "alerts" ||
		!reflect.DeepEqual(change.Left, []int64{2, 5, 6}) ||
		!reflect.DeepEqual(change.Close, []int64{2, 5}) ||
		len(change.Detach) != 0 {
		t.Errorf("change = %+v", change)
	}
	dissolved := SettleDissolvedThreads(known)
	if len(dissolved.Opened) != 0 ||
		!reflect.DeepEqual(dissolved.Left, []int64{1, 2, 5, 6}) ||
		!reflect.DeepEqual(dissolved.Close, []int64{1, 2, 4}) ||
		!reflect.DeepEqual(dissolved.Detach, []int64{5}) {
		t.Errorf("dissolved = %+v", dissolved)
	}
}
