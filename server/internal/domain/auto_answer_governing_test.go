package domain

import (
	"testing"
	"time"

	"odea/shared/apiv3"
)

func TestAutoAnswerGoverningScope(t *testing.T) {
	proj := func(th apiv3.AutoAnswerThreshold) *AutoAnswerSetting { s := setting(th); return &s }
	cases := []struct {
		name      string
		facts     AutoAnswerFacts
		threshold apiv3.AutoAnswerThreshold
		scope     apiv3.AutoAnswerScope
	}{
		{
			name:      "project above global governs",
			facts:     AutoAnswerFacts{Global: setting(apiv3.AutoAnswerThresholdFrom80), Project: proj(apiv3.AutoAnswerThresholdFrom95)},
			threshold: apiv3.AutoAnswerThresholdFrom95, scope: apiv3.AutoAnswerScopeProject,
		},
		{
			name:      "project below global governs",
			facts:     AutoAnswerFacts{Global: setting(apiv3.AutoAnswerThresholdFrom95), Project: proj(apiv3.AutoAnswerThresholdFrom80)},
			threshold: apiv3.AutoAnswerThresholdFrom80, scope: apiv3.AutoAnswerScopeProject,
		},
		{
			name:      "project never governs over a global on",
			facts:     AutoAnswerFacts{Global: setting(apiv3.AutoAnswerThresholdFrom80), Project: proj(apiv3.AutoAnswerThresholdNever)},
			threshold: apiv3.AutoAnswerThresholdNever, scope: apiv3.AutoAnswerScopeProject,
		},
		{
			name:      "same as global: the global one governs",
			facts:     AutoAnswerFacts{Global: setting(apiv3.AutoAnswerThresholdFrom90), Project: &AutoAnswerSetting{}},
			threshold: apiv3.AutoAnswerThresholdFrom90, scope: apiv3.AutoAnswerScopeGlobal,
		},
		{
			name:      "card without project: the global one governs",
			facts:     AutoAnswerFacts{Global: setting(apiv3.AutoAnswerThresholdFrom90)},
			threshold: apiv3.AutoAnswerThresholdFrom90, scope: apiv3.AutoAnswerScopeGlobal,
		},
		{
			name:      "global absent reads as never",
			facts:     AutoAnswerFacts{},
			threshold: apiv3.AutoAnswerThresholdNever, scope: apiv3.AutoAnswerScopeGlobal,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, scope := tc.facts.Governing()
			if got.Threshold != tc.threshold || scope != tc.scope {
				t.Fatalf("got (%q, %q), want (%q, %q)", got.Threshold, scope, tc.threshold, tc.scope)
			}
		})
	}
}

func TestAutoAnswerGoverningRemovedProjectDatesTheChange(t *testing.T) {
	removedAt := autoAnswerT0.Add(time.Minute)
	f := AutoAnswerFacts{
		Global:  setting(apiv3.AutoAnswerThresholdFrom80),
		Project: &AutoAnswerSetting{SetAt: removedAt},
	}
	got, scope := f.Governing()
	if scope != apiv3.AutoAnswerScopeGlobal || got.Threshold != apiv3.AutoAnswerThresholdFrom80 {
		t.Fatalf("got (%q, %q), want the global threshold", got.Threshold, scope)
	}
	if !got.SetAt.Equal(removedAt) {
		t.Fatalf("set at %v, want %v", got.SetAt, removedAt)
	}
}

func TestAutoAnswerScopeClosedList(t *testing.T) {
	for _, s := range apiv3.AllAutoAnswerScopes() {
		if !s.Valid() {
			t.Fatalf("%q is listed but not valid", s)
		}
	}
	if apiv3.AutoAnswerScope("").Valid() || apiv3.AutoAnswerScope("both").Valid() {
		t.Fatal("unknown scopes must not be valid")
	}
}
