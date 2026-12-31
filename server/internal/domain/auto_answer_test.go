package domain

import (
	"testing"
	"time"

	"odea/shared/apiv3"
)

var autoAnswerT0 = time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)

func okCard() AutoAnswerCard {
	zero := 0
	return AutoAnswerCard{
		At: autoAnswerT0, OptionCount: 2, Recommended: &zero, Confidences: []int{92, 8},
		Stakes: apiv3.CardStakesNone, HumanCount: 1,
	}
}

func setting(t apiv3.AutoAnswerThreshold) AutoAnswerSetting {
	return AutoAnswerSetting{Threshold: t, SetAt: autoAnswerT0.Add(-time.Hour)}
}

func okThresholds() AutoAnswerThresholds {
	return AutoAnswerThresholds{Global: setting(apiv3.AutoAnswerThresholdFrom90)}
}

func TestPlanAutoAnswerDeparture(t *testing.T) {
	got := PlanAutoAnswer(okCard(), okThresholds(), autoAnswerT0.Add(time.Hour))
	if !got.Answered() || !got.DepartAt.Equal(autoAnswerT0.Add(2*time.Minute)) {
		t.Fatalf("got %+v, want departure at card time + 2 minutes", got)
	}
}

// Each case breaks one rule; the pairs check that the earlier reason wins.
func TestPlanAutoAnswerReasons(t *testing.T) {
	one := 1
	cases := []struct {
		name string
		edit func(*AutoAnswerCard, *AutoAnswerThresholds)
		want apiv3.AutoAnswerReason
	}{
		{"no options", func(c *AutoAnswerCard, _ *AutoAnswerThresholds) { c.OptionCount = 0; c.Confidences = nil }, apiv3.AutoAnswerReasonNoOptions},
		{"no recommendation", func(c *AutoAnswerCard, _ *AutoAnswerThresholds) { c.Recommended = nil }, apiv3.AutoAnswerReasonNoRecommendation},
		{"recommendation is not option 1", func(c *AutoAnswerCard, _ *AutoAnswerThresholds) { c.Recommended = &one }, apiv3.AutoAnswerReasonNoRecommendation},
		{"no confidence", func(c *AutoAnswerCard, _ *AutoAnswerThresholds) { c.Confidences = nil }, apiv3.AutoAnswerReasonNoConfidence},
		{"option 1 not the strict maximum", func(c *AutoAnswerCard, _ *AutoAnswerThresholds) { c.Confidences = []int{50, 50} }, apiv3.AutoAnswerReasonNoConfidence},
		{"stakes", func(c *AutoAnswerCard, _ *AutoAnswerThresholds) { c.Stakes = apiv3.CardStakesSpending }, apiv3.AutoAnswerReasonStakes},
		{"stakes missing", func(c *AutoAnswerCard, _ *AutoAnswerThresholds) { c.Stakes = "" }, apiv3.AutoAnswerReasonStakes},
		{"foreign author", func(c *AutoAnswerCard, _ *AutoAnswerThresholds) { c.AuthorForeign = true }, apiv3.AutoAnswerReasonForeignAuthor},
		{"shared thread", func(c *AutoAnswerCard, _ *AutoAnswerThresholds) { c.ThreadShared = true }, apiv3.AutoAnswerReasonSharedThread},
		{"several humans", func(c *AutoAnswerCard, _ *AutoAnswerThresholds) { c.HumanCount = 2 }, apiv3.AutoAnswerReasonSeveralHumans},
		{"each answers", func(c *AutoAnswerCard, _ *AutoAnswerThresholds) { c.AnswerMode = apiv3.QuestionAnswerModeEach }, apiv3.AutoAnswerReasonEachAnswers},
		{"timed", func(c *AutoAnswerCard, _ *AutoAnswerThresholds) { c.Timed = true }, apiv3.AutoAnswerReasonTimed},
		{"held", func(c *AutoAnswerCard, _ *AutoAnswerThresholds) { c.Held = true }, apiv3.AutoAnswerReasonHeld},
		{"off", func(_ *AutoAnswerCard, th *AutoAnswerThresholds) { th.Global = setting(apiv3.AutoAnswerThresholdNever) }, apiv3.AutoAnswerReasonOff},
		{"global absent", func(_ *AutoAnswerCard, th *AutoAnswerThresholds) { th.Global = AutoAnswerSetting{} }, apiv3.AutoAnswerReasonOff},
		{"before setting", func(c *AutoAnswerCard, th *AutoAnswerThresholds) { th.Global.SetAt = c.At.Add(time.Second) }, apiv3.AutoAnswerReasonBeforeSetting},
		{"below threshold", func(c *AutoAnswerCard, _ *AutoAnswerThresholds) { c.Confidences = []int{89, 11} }, apiv3.AutoAnswerReasonBelowThreshold},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c, th := okCard(), okThresholds()
			tc.edit(&c, &th)
			got := PlanAutoAnswer(c, th, autoAnswerT0)
			if got.Reason != tc.want || got.Answered() {
				t.Fatalf("got %+v, want reason %s", got, tc.want)
			}
		})
	}
}

// One table row per neighbouring pair of the check order: both faults present,
// the earlier reason is the one reported.
func TestPlanAutoAnswerOrderPairs(t *testing.T) {
	zero, one := 0, 1
	faults := map[apiv3.AutoAnswerReason]func(*AutoAnswerCard, *AutoAnswerThresholds){
		apiv3.AutoAnswerReasonNoOptions:        func(c *AutoAnswerCard, _ *AutoAnswerThresholds) { c.OptionCount = 0 },
		apiv3.AutoAnswerReasonNoRecommendation: func(c *AutoAnswerCard, _ *AutoAnswerThresholds) { c.Recommended = &one },
		apiv3.AutoAnswerReasonNoConfidence:     func(c *AutoAnswerCard, _ *AutoAnswerThresholds) { c.Confidences = []int{40, 40} },
		apiv3.AutoAnswerReasonStakes:           func(c *AutoAnswerCard, _ *AutoAnswerThresholds) { c.Stakes = apiv3.CardStakesDeletion },
		apiv3.AutoAnswerReasonForeignAuthor:    func(c *AutoAnswerCard, _ *AutoAnswerThresholds) { c.AuthorForeign = true },
		apiv3.AutoAnswerReasonSharedThread:     func(c *AutoAnswerCard, _ *AutoAnswerThresholds) { c.ThreadShared = true },
		apiv3.AutoAnswerReasonSeveralHumans:    func(c *AutoAnswerCard, _ *AutoAnswerThresholds) { c.HumanCount = 3 },
		apiv3.AutoAnswerReasonEachAnswers:      func(c *AutoAnswerCard, _ *AutoAnswerThresholds) { c.AnswerMode = apiv3.QuestionAnswerModeEach },
		apiv3.AutoAnswerReasonTimed:            func(c *AutoAnswerCard, _ *AutoAnswerThresholds) { c.Timed = true },
		apiv3.AutoAnswerReasonHeld:             func(c *AutoAnswerCard, _ *AutoAnswerThresholds) { c.Held = true },
		apiv3.AutoAnswerReasonOff: func(_ *AutoAnswerCard, th *AutoAnswerThresholds) {
			th.Global = setting(apiv3.AutoAnswerThresholdNever)
		},
		apiv3.AutoAnswerReasonBeforeSetting: func(c *AutoAnswerCard, th *AutoAnswerThresholds) {
			th.Global = AutoAnswerSetting{Threshold: apiv3.AutoAnswerThresholdFrom90, SetAt: c.At.Add(time.Minute)}
		},
		apiv3.AutoAnswerReasonBelowThreshold: func(c *AutoAnswerCard, _ *AutoAnswerThresholds) { c.Confidences = []int{70, 30} },
	}
	order := apiv3.AllAutoAnswerReasons()
	for i := 0; i+1 < len(order); i++ {
		first, second := order[i], order[i+1]
		t.Run(string(first)+" before "+string(second), func(t *testing.T) {
			c, th := okCard(), okThresholds()
			c.Recommended = &zero
			// "off" and "before setting" read the same threshold: build the
			// second fault first so the first one overrides it when needed.
			faults[second](&c, &th)
			faults[first](&c, &th)
			if got := PlanAutoAnswer(c, th, autoAnswerT0); got.Reason != first {
				t.Fatalf("got %s, want %s to win over %s", got.Reason, first, second)
			}
		})
	}
}

func TestPlanAutoAnswerThresholdBoundaries(t *testing.T) {
	cases := []struct {
		th   apiv3.AutoAnswerThreshold
		conf int
		want apiv3.AutoAnswerReason
	}{
		{apiv3.AutoAnswerThresholdFrom95, 95, ""},
		{apiv3.AutoAnswerThresholdFrom95, 94, apiv3.AutoAnswerReasonBelowThreshold},
		{apiv3.AutoAnswerThresholdFrom90, 90, ""},
		{apiv3.AutoAnswerThresholdFrom90, 89, apiv3.AutoAnswerReasonBelowThreshold},
		{apiv3.AutoAnswerThresholdFrom80, 80, ""},
		{apiv3.AutoAnswerThresholdFrom80, 79, apiv3.AutoAnswerReasonBelowThreshold},
		{apiv3.AutoAnswerThresholdNever, 100, apiv3.AutoAnswerReasonOff},
	}
	for _, tc := range cases {
		c := okCard()
		c.Confidences = []int{tc.conf, 0}
		got := PlanAutoAnswer(c, AutoAnswerThresholds{Global: setting(tc.th)}, autoAnswerT0)
		if got.Reason != tc.want {
			t.Errorf("%s at %d: got %q, want %q", tc.th, tc.conf, got.Reason, tc.want)
		}
	}
}

func TestPlanAutoAnswerProjectOverGlobal(t *testing.T) {
	proj := func(th apiv3.AutoAnswerThreshold) *AutoAnswerSetting { s := setting(th); return &s }
	cases := []struct {
		name string
		th   AutoAnswerThresholds
		conf int
		want apiv3.AutoAnswerReason
	}{
		{"project stricter than global", AutoAnswerThresholds{Global: setting(apiv3.AutoAnswerThresholdFrom80), Project: proj(apiv3.AutoAnswerThresholdFrom95)}, 90, apiv3.AutoAnswerReasonBelowThreshold},
		{"project looser than global", AutoAnswerThresholds{Global: setting(apiv3.AutoAnswerThresholdFrom95), Project: proj(apiv3.AutoAnswerThresholdFrom80)}, 85, ""},
		{"project never over global on", AutoAnswerThresholds{Global: setting(apiv3.AutoAnswerThresholdFrom80), Project: proj(apiv3.AutoAnswerThresholdNever)}, 99, apiv3.AutoAnswerReasonOff},
		{"project on over global never", AutoAnswerThresholds{Global: setting(apiv3.AutoAnswerThresholdNever), Project: proj(apiv3.AutoAnswerThresholdFrom80)}, 85, ""},
		{"project absent uses global", AutoAnswerThresholds{Global: setting(apiv3.AutoAnswerThresholdFrom80)}, 85, ""},
		{"project empty uses global", AutoAnswerThresholds{Global: setting(apiv3.AutoAnswerThresholdFrom95), Project: &AutoAnswerSetting{}}, 85, apiv3.AutoAnswerReasonBelowThreshold},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := okCard()
			c.Confidences = []int{tc.conf, 0}
			if got := PlanAutoAnswer(c, tc.th, autoAnswerT0); got.Reason != tc.want {
				t.Fatalf("got %q, want %q", got.Reason, tc.want)
			}
		})
	}
}

func TestPlanAutoAnswerCardOlderThanChange(t *testing.T) {
	c := okCard()
	// Global changed after the card: before_setting, even though the project is looser than the card age.
	th := AutoAnswerThresholds{Global: AutoAnswerSetting{Threshold: apiv3.AutoAnswerThresholdFrom80, SetAt: c.At.Add(time.Second)}}
	if got := PlanAutoAnswer(c, th, c.At); got.Reason != apiv3.AutoAnswerReasonBeforeSetting {
		t.Fatalf("global: got %q", got.Reason)
	}
	// The project change is the one that counts when the project threshold is set.
	th.Global.SetAt = c.At.Add(-time.Hour)
	th.Project = &AutoAnswerSetting{Threshold: apiv3.AutoAnswerThresholdFrom80, SetAt: c.At.Add(time.Second)}
	if got := PlanAutoAnswer(c, th, c.At); got.Reason != apiv3.AutoAnswerReasonBeforeSetting {
		t.Fatalf("project: got %q", got.Reason)
	}
	// A card posted exactly at the change is not older than it.
	th.Project.SetAt = c.At
	if got := PlanAutoAnswer(c, th, c.At); !got.Answered() {
		t.Fatalf("same instant: got %q", got.Reason)
	}
}

func TestValidateConfidences(t *testing.T) {
	cases := []struct {
		name string
		c    []int
		n    int
		want bool
	}{
		{"two options", []int{90, 10}, 2, true},
		{"three options total 100", []int{60, 30, 10}, 3, true},
		{"single option", []int{100}, 1, true},
		{"total above 100", []int{90, 20}, 2, false},
		{"tie with option 1", []int{50, 50}, 2, false},
		{"later option higher", []int{40, 60}, 2, false},
		{"negative", []int{90, -1}, 2, false},
		{"above 100", []int{101, 0}, 2, false},
		{"wrong length", []int{90}, 2, false},
		{"no options", nil, 0, false},
	}
	for _, tc := range cases {
		if got := ValidateConfidences(tc.c, tc.n); got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestCanTransitionAutoAnswer(t *testing.T) {
	for _, from := range apiv3.AllAutoAnswerStatuses() {
		for _, to := range apiv3.AllAutoAnswerStatuses() {
			want := from == apiv3.AutoAnswerStatusSent && to == apiv3.AutoAnswerStatusCorrected
			if got := CanTransitionAutoAnswer(from, to); got != want {
				t.Errorf("%s -> %s: got %v, want %v", from, to, got, want)
			}
		}
	}
}
