package domain

import (
	"testing"
	"time"

	"odea/shared/apiv3"
)

var usageModelsStart = time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)

// usageModelsFixture adds finished launches of one session each.
type usageModelsFixture struct{ in UsageModelsInput }

func newUsageModelsFixture() *usageModelsFixture {
	return &usageModelsFixture{in: UsageModelsInput{
		Since:    usageModelsStart,
		Launched: map[int64]bool{},
		Plans: map[int64]UsagePlanWindow{
			1: {Window: "7d", MeasureCount: 6},
			2: {Window: "5h", MeasureCount: 4},
		},
	}}
}

func (f *usageModelsFixture) add(id, account int64, model string, share float64) {
	level, tier, calls := apiv3.CognitiveLevelStandard, apiv3.BillingTierPaid, id*10
	margin := share / 10
	f.in.Items = append(f.in.Items, apiv3.UsageSessionItem{
		ID: id, Model: &model, Level: &level, ToolAccountID: &account, BillingTier: &tier,
		QuotaSharePct: &share, QuotaErrorMarginPct: &margin,
		Measures: apiv3.UsageMeasureTotals{Calls: &calls},
	})
	end := usageModelsStart.Add(time.Hour + time.Duration(id)*time.Minute)
	f.in.Chain = append(f.in.Chain, UsageChainSession{ID: id, StartedAt: usageModelsStart.Add(time.Hour), EndedAt: &end})
	f.in.Launched[id] = true
}

func (f *usageModelsFixture) item(id int64) *apiv3.UsageSessionItem {
	for i := range f.in.Items {
		if f.in.Items[i].ID == id {
			return &f.in.Items[i]
		}
	}
	return nil
}

func TestBuildUsageModelsSmallSampleShowsNoMedian(t *testing.T) {
	t.Parallel()
	f := newUsageModelsFixture()
	for id := int64(1); id < UsageModelsMinLaunches; id++ {
		f.add(id, 1, "m-a", 2)
	}
	row := BuildUsageModels(f.in).Paid[0]
	if row.Enough || row.Launches != UsageModelsMinLaunches-1 || row.MedianSharePct != nil ||
		row.MedianRequests != nil || row.MedianDurationS != nil || row.AverageHandoffs != nil {
		t.Fatalf("small sample = %+v", row)
	}
}

func TestBuildUsageModelsMediansAndMargin(t *testing.T) {
	t.Parallel()
	f := newUsageModelsFixture()
	for id := int64(1); id <= 6; id++ {
		f.add(id, 1, "m-a", float64(id))
	}
	row := BuildUsageModels(f.in).Paid[0]
	if !row.Enough || *row.MedianSharePct != 3.5 || *row.MedianMarginPct != 0.35 ||
		*row.MedianRequests != 35 || *row.MedianDurationS != 210 || *row.AverageHandoffs != 0 ||
		*row.Window != "7d" || *row.MeasureCount != 6 {
		t.Fatalf("row = %+v", row)
	}
	f.item(4).QuotaErrorMarginPct = nil
	if row = BuildUsageModels(f.in).Paid[0]; row.MedianSharePct == nil || row.MedianMarginPct != nil {
		t.Fatalf("an unknown margin of a median launch must stay unknown: %+v", row)
	}
}

func TestBuildUsageModelsNeverMixesPlansOrWindows(t *testing.T) {
	t.Parallel()
	f := newUsageModelsFixture()
	f.add(1, 1, "m-a", 1)
	f.add(2, 2, "m-a", 1)
	got := BuildUsageModels(f.in)
	if len(got.Paid) != 2 || *got.Paid[0].Window != "7d" || *got.Paid[1].Window != "5h" {
		t.Fatalf("one row per plan and window: %+v", got.Paid)
	}
	f.in.Edges = []UsageChainEdge{{PredecessorID: 1, SuccessorID: 2, Trigger: HandoffTriggerManual}}
	if got = BuildUsageModels(f.in); len(got.Paid) != 0 || got.MixedPlans != 1 {
		t.Fatalf("a launch crossing plans is left out: %+v", got)
	}
}

func TestBuildUsageModelsHandoffCountsForTheStartingModel(t *testing.T) {
	t.Parallel()
	f := newUsageModelsFixture()
	f.add(1, 1, "m-a", 1)
	f.add(2, 1, "m-b", 2)
	f.add(3, 1, "m-b", 4)
	f.in.Edges = []UsageChainEdge{
		{PredecessorID: 1, SuccessorID: 2, Trigger: HandoffTriggerAuto},
		{PredecessorID: 2, SuccessorID: 3, Trigger: HandoffTriggerHibernate},
	}
	f.in.Chain[1].CreditSwitched = true
	f.in.Chain[2].TurnFailure = apiv3.TurnFailureNetwork
	got := BuildUsageModels(f.in)
	if len(got.Paid) != 1 || got.Paid[0].Model != "m-a" || got.Paid[0].Launches != 1 ||
		got.Paid[0].RanOut != 1 || got.Paid[0].Incidents != 1 {
		t.Fatalf("one launch for the model that started: %+v", got.Paid)
	}
}

func TestBuildUsageModelsUnknownShareIsAbsentNeverZero(t *testing.T) {
	t.Parallel()
	f := newUsageModelsFixture()
	f.add(1, 1, "m-a", 1)
	f.item(1).QuotaSharePct = nil
	got := BuildUsageModels(f.in)
	if len(got.Paid) != 0 || got.UnknownShare != 1 {
		t.Fatalf("unknown share: %+v", got)
	}
}

func TestBuildUsageModelsOnlyFinishedOdeaLaunchesOfThePeriod(t *testing.T) {
	t.Parallel()
	f := newUsageModelsFixture()
	f.add(1, 1, "m-a", 1) // still open
	f.add(2, 1, "m-a", 1) // handoff open
	f.add(3, 1, "m-a", 1) // not made by Odea
	f.add(4, 1, "m-a", 1) // started before the period
	f.in.Chain[0].EndedAt = nil
	f.in.Chain[1].HandoffOpen = true
	f.in.Launched[3] = false
	f.in.Chain[3].StartedAt = usageModelsStart.Add(-time.Minute)
	got := BuildUsageModels(f.in)
	if len(got.Paid)+len(got.Unshared)+got.UnknownShare+got.MixedPlans != 0 {
		t.Fatalf("got %+v", got)
	}
}

func TestBuildUsageModelsListsFreeLaunchesApartWithoutShare(t *testing.T) {
	t.Parallel()
	f := newUsageModelsFixture()
	for id := int64(1); id <= 5; id++ {
		f.add(id, 1, "m-free", 1)
		tier := apiv3.BillingTierFree
		f.item(id).BillingTier = &tier
	}
	got := BuildUsageModels(f.in)
	if len(got.Paid) != 0 || len(got.Unshared) != 1 {
		t.Fatalf("got %+v", got)
	}
	row := got.Unshared[0]
	if !row.Enough || row.MedianSharePct != nil || row.Window != nil || row.MedianRequests == nil {
		t.Fatalf("free row = %+v", row)
	}
}
