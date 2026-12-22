package apiv3

import "testing"

func TestUsageScreenClosedLists(t *testing.T) {
	t.Parallel()

	for _, tier := range AllBillingTiers() {
		if !tier.Valid() {
			t.Fatalf("BillingTier(%q).Valid = false", tier)
		}
	}
	if BillingTier("pro").Valid() {
		t.Fatal("unexpected valid BillingTier(pro)")
	}
	if got, err := ParseUsageBillingTierFilter("all"); err != nil || got != nil {
		t.Fatalf("ParseUsageBillingTierFilter(all) = (%v, %v), want (nil, nil)", got, err)
	}
	if got, err := ParseUsageBillingTierFilter(" PAID "); err != nil || got == nil || *got != BillingTierPaid {
		t.Fatalf("ParseUsageBillingTierFilter(PAID) = (%v, %v), want paid", got, err)
	}
	if _, err := ParseUsageBillingTierFilter("tier"); err == nil {
		t.Fatal("expected error for invalid billing tier filter")
	}

	if m, err := ParseUsageMetric("cache_write"); err != nil || m != UsageMetricCacheWrite {
		t.Fatalf("ParseUsageMetric(cache_write) = (%q, %v)", m, err)
	}
	if _, err := ParseUsageMetric("unknown"); err == nil {
		t.Fatal("expected error for unknown metric")
	}

	if g, err := ParseUsageGroupBy("billing_tier"); err != nil || g != UsageGroupByBillingTier {
		t.Fatalf("ParseUsageGroupBy(billing_tier) = (%q, %v)", g, err)
	}
	if _, err := ParseUsageGroupBy("tier"); err == nil {
		t.Fatal("expected error for 'tier' (must be 'billing_tier')")
	}

	for _, c := range AllUsageHeadlineCases() {
		if !c.Valid() {
			t.Fatalf("UsageHeadlineCase(%q).Valid = false", c)
		}
	}
	for _, c := range AllUsageHandoffCauses() {
		if !c.Valid() {
			t.Fatalf("UsageHandoffCause(%q).Valid = false", c)
		}
	}
	for _, b := range AllUsageContextBuckets() {
		if !b.Valid() {
			t.Fatalf("UsageContextBucket(%q).Valid = false", b)
		}
	}
	for _, k := range AllUsageMinuteEventKinds() {
		if !k.Valid() {
			t.Fatalf("UsageMinuteEventKind(%q).Valid = false", k)
		}
	}
	for _, w := range AllUsageWindowNames() {
		if !w.Valid() {
			t.Fatalf("UsageWindowName(%q).Valid = false", w)
		}
	}
	if UsageWindowName("6h").Valid() {
		t.Fatal("unexpected valid UsageWindowName(6h)")
	}
	for _, l := range AllCognitiveLevels() {
		if !l.Valid() {
			t.Fatalf("CognitiveLevel(%q).Valid = false", l)
		}
	}
	for _, v := range AllQuotaForecastVerdicts() {
		if !v.Valid() {
			t.Fatalf("QuotaForecastVerdict(%q).Valid = false", v)
		}
	}
	for _, s := range AllQuotaEstimateStates() {
		if !s.Valid() {
			t.Fatalf("QuotaEstimateState(%q).Valid = false", s)
		}
	}
	if QuotaEstimateState("optimistic").Valid() {
		t.Fatal("unexpected valid QuotaEstimateState(optimistic)")
	}
}
