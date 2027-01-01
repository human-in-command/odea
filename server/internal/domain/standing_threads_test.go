package domain

import (
	"reflect"
	"testing"
)

func TestSettleStandingThreads(t *testing.T) {
	plan := StructurePlan{
		Threads:   []PlanThread{{Key: "daily"}, {Key: "alerts"}},
		Templates: []PlanThread{{Key: "review"}},
	}
	known := []CrewThreadOrigin{
		{ThreadID: 1, Kind: StructureObjectThread, Key: "daily", IsKept: true},
		{ThreadID: 2, Kind: StructureObjectThread, Key: "gone", IsKept: true},
		{ThreadID: 3, Kind: StructureObjectThread, Key: "alerts"},
		{ThreadID: 4, Kind: StructureObjectTemplate, Key: "review"},
	}
	change := plan.SettleStandingThreads(known)
	if len(change.Opened) != 1 || change.Opened[0].Key != "alerts" || !reflect.DeepEqual(change.Left, []int64{2}) {
		t.Errorf("change = %+v, want alerts opened and thread 2 left", change)
	}
	if removed := (StructurePlan{}).SettleStandingThreads(known); len(removed.Opened) != 0 || !reflect.DeepEqual(removed.Left, []int64{1, 2}) {
		t.Errorf("without a plan = %+v, want threads 1 and 2 left", removed)
	}
}
