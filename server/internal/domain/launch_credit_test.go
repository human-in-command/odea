package domain

import (
	"math"
	"testing"
	"time"
)

func TestDatedCreditPace(t *testing.T) {
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	day := 24 * time.Hour
	fromNow := func(offset time.Duration) *time.Time { moment := now.Add(offset); return &moment }
	amount := func(value float64) *float64 { return &value }
	credit := func(used float64, starts, ends *time.Time) QuotaWindow {
		return QuotaWindow{WindowName: "credit", Utilization: amount(used), Used: amount(used), Limit: amount(100),
			StartsAt: starts, ResetsAt: ends}
	}
	weekly := QuotaWindow{WindowName: "week", Utilization: amount(20), ResetsAt: fromNow(6 * day)}
	place := func(win QuotaWindow) LaunchPlace {
		view := BuildScopedQuotaAccount("prov", []QuotaWindow{win}, now)
		return Arbiter{}.PlaceOf("prov", nil, map[string]QuotaAccount{"prov": view})
	}
	for _, tc := range []struct {
		name string
		win  QuotaWindow
		tier int
		pace float64
	}{
		{"on pace", credit(50, fromNow(-10*day), fromNow(10*day)), tierRoom, 1},
		{"ahead of pace", credit(75, fromNow(-10*day), fromNow(10*day)), tierRoom, 0.5},
		{"nearing expiry", credit(50, fromNow(-18*day), fromNow(2*day)), tierRoom, 5},
		{"expired", credit(10, fromNow(-10*day), fromNow(-time.Hour)), tierFull, 0},
		{"exhausted", credit(100, nil, fromNow(10*day)), tierFull, 0},
		{"no start, far expiry", credit(20, nil, fromNow(300*day)), tierRoom, 0.8},
		{"no start, near expiry", credit(20, nil, fromNow(3*day)), tierRoom, 8},
		{"no date", credit(20, nil, nil), tierRoom, 0.8},
		{"no limit", QuotaWindow{WindowName: "credit", Utilization: amount(0), Used: amount(3)}, tierUnread, 0},
		{"share unknown", QuotaWindow{WindowName: "credit", Used: amount(3), Limit: amount(100)}, tierUnread, 0},
		{"balance with limit", QuotaWindow{WindowName: "balance", Utilization: amount(150), Limit: amount(200)}, tierRoom, 0.75},
		{"balance without limit", QuotaWindow{WindowName: "balance", Utilization: amount(150)}, tierUnread, 0},
		{"empty balance", QuotaWindow{WindowName: "balance", Utilization: amount(0)}, tierFull, 0},
		{"weekly plan", weekly, tierRoom, 0.8 / (6.0 / 7)},
	} {
		got := place(tc.win)
		if got.tier != tc.tier || (tc.tier == tierRoom && math.Abs(got.score-tc.pace) > 1e-9) {
			t.Errorf("%s: tier %d pace %v, want tier %d pace %v", tc.name, got.tier, got.score, tc.tier, tc.pace)
		}
	}
	if place(credit(20, nil, fromNow(3*day))).Compare(place(weekly)) >= 0 {
		t.Error("a credit about to expire comes before a weekly plan")
	}
	monthly := QuotaWindow{WindowName: "month", Utilization: amount(20), ResetsAt: fromNow(20 * day)}
	if place(credit(20, nil, fromNow(2*day))).Compare(place(monthly)) >= 0 {
		t.Error("a credit about to expire comes before a monthly plan")
	}
}
