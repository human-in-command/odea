package domain

import (
	"slices"
	"testing"
	"testing/fstest"
	"time"
)

func googleLines(rank int) []AvailableModel {
	var out []AvailableModel
	for _, m := range ShippedModels() {
		if m.Tool == "gemini" && m.ServesRank(rank) {
			out = append(out, m)
		}
	}
	return out
}

func servingIDs(models []AvailableModel, rank int) []string {
	var out []string
	for _, m := range models {
		if m.ServesRank(rank) {
			out = append(out, m.ID)
		}
	}
	return out
}

func TestLevelWinnersKeepsOneModelPerQuotaScope(t *testing.T) {
	arb := NewDefaultArbiter()
	for rank, want := range map[int][]string{
		AdvancedRank: {"gemini-4-neon-high", "claude-sonnet-5-5"},
		ExpertRank:   {"claude-opus-5-5", "gemini-4-neon-xhigh"},
	} {
		if got := servingIDs(arb.LevelWinners(googleLines(rank), nil), rank); !slices.Equal(got, want) {
			t.Errorf("rank %d: winners = %v, want %v", rank, got, want)
		}
	}
}

func TestLevelWinnersRemovesTheLoserFromThatLevelOnly(t *testing.T) {
	first := AvailableModel{ID: "first", Rank: AdvancedRank, Account: "zai", Tool: "zcode"}
	ranged := AvailableModel{ID: "ranged", Rank: BasicRank, UpToRank: AdvancedRank, Account: "zai", Tool: "zcode"}
	got := NewDefaultArbiter().LevelWinners([]AvailableModel{first, ranged}, nil)
	if want := []int{BasicRank, StandardRank}; !slices.Equal(got[1].ServedLevels(), want) {
		t.Fatalf("ranged serves %v, want %v", got[1].ServedLevels(), want)
	}
	if !got[0].ServesRank(AdvancedRank) {
		t.Fatalf("the first model of the level lost it: %+v", got[0])
	}
}

func TestLevelWinnersKeepsOneOfferPerSlotWithBestTool(t *testing.T) {
	models := []AvailableModel{
		offerOf("opencode", "local", "box/model-a", StandardRank),
		offerOf("pi", "local", "box/model-b", StandardRank),
		offerOf("pi", "local", "box/model-a", StandardRank),
	}
	got := servingIDs(NewDefaultArbiter().LevelWinners(models, nil), StandardRank)
	if want := []string{"box/model-a"}; !slices.Equal(got, want) {
		t.Fatalf("winners = %v, want %v (pi wins the slot, then model-a)", got, want)
	}
}

func TestLevelWinnersKeepsOneModelPerSubscription(t *testing.T) {
	first := AvailableModel{ID: "m-1", Rank: ExpertRank, Account: "openai", ToolAccountID: 1, Tool: "codex"}
	second := first
	second.ToolAccountID = 2
	got := NewDefaultArbiter().LevelWinners([]AvailableModel{first, second}, nil)
	if !got[0].ServesRank(ExpertRank) || !got[1].ServesRank(ExpertRank) {
		t.Fatalf("two subscriptions each keep their model: %+v", got)
	}
}

func TestChooseTakesTheNextLineAfterARemovedModel(t *testing.T) {
	const google = int64(1)
	lines := googleLines(ExpertRank)
	for i := range lines {
		lines[i].ToolAccountID = google
	}
	accounts := []ToolAccount{{ID: google, Provider: "google"}}
	bound := google
	installations := []Installation{{Tool: "gemini", ToolAccountID: &bound}}
	tried := []TriedAttempt{{Account: google, Model: "claude-opus-5-5"}, {Account: google, Model: "gemini-4-neon-xhigh"}}

	left := FilterModelsForTried(lines, accounts, installations, tried)
	choice := NewDefaultArbiter().Choose(left, nil, ExpertRank, nil)
	if choice == nil || choice.Model.ID != "gemini-4-carbon-high" {
		t.Fatalf("choice = %+v, want gemini-4-carbon-high", choice)
	}
}

func TestLevelWinnersPutsTheOwnersChoiceBeforeAnotherToolsDefault(t *testing.T) {
	arb := NewDefaultArbiter()
	choice := []LevelModelChoice{{Tool: "pi", Provider: "zai", LevelRank: StandardRank, ModelID: "glm-b"}}
	for _, defaultTool := range []string{"opencode", "zcode"} {
		catalog := []AvailableModel{
			offerOf(defaultTool, "zai", "glm-a", StandardRank),
			offerOf("pi", "zai", "glm-b", BasicRank),
		}
		got := servingIDs(arb.LevelWinners(ApplyLevelChoices(catalog, choice, nil), nil), StandardRank)
		if !slices.Equal(got, []string{"glm-b"}) {
			t.Errorf("%s: launch candidates = %v, want the chosen glm-b", defaultTool, got)
		}
		panel := arb.EvaluateLevelCandidates(catalog, choice, nil, nil, StandardRank, nil, nil)
		if len(panel) != 1 || panel[0].ModelID != "glm-b" {
			t.Errorf("%s: panel candidates = %+v, want the chosen glm-b", defaultTool, panel)
		}
	}
}

func TestLevelWinnersKeepsTheUsualOrderBetweenTwoChoices(t *testing.T) {
	choices := []LevelModelChoice{
		{Tool: "opencode", Provider: "zai", LevelRank: StandardRank, ModelID: "glm-a"},
		{Tool: "zcode", Provider: "zai", LevelRank: StandardRank, ModelID: "glm-b"},
	}
	catalog := []AvailableModel{
		offerOf("opencode", "zai", "glm-a", StandardRank),
		offerOf("zcode", "zai", "glm-b", StandardRank),
	}
	got := servingIDs(NewDefaultArbiter().LevelWinners(ApplyLevelChoices(catalog, choices, nil), nil), StandardRank)
	if !slices.Equal(got, []string{"glm-b"}) {
		t.Fatalf("winners = %v, want the native tool's choice", got)
	}
}

func reverseModels(models []AvailableModel) []AvailableModel {
	out := slices.Clone(models)
	slices.Reverse(out)
	return out
}

func TestLevelWinnersSingleWinnerForAnthropicOpusAndSonnetAtSameLevel(t *testing.T) {
	t.Cleanup(func() { LoadInstanceModels(fstest.MapFS{}) })
	_, problems := LoadInstanceModels(fstest.MapFS{
		"claude-code.json": &fstest.MapFile{Data: []byte(`{"provider":"anthropic","models":[
			{"model":"claude-opus-5-5","effort":"high","level":"expert"},
			{"model":"claude-sonnet-5-5","effort":"medium","level":"expert"}
		]}`)},
	})
	if len(problems) != 0 {
		t.Fatalf("LoadInstanceModels problems: %v", problems)
	}
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	u30, u40, u20 := 30.0, 40.0, 20.0
	models := []AvailableModel{
		{ID: "claude-opus-5-5", Effort: "high", Rank: ExpertRank, Account: "anthropic", ToolAccountID: 1, Tool: "claude-code"},
		{ID: "claude-sonnet-5-5", Effort: "medium", Rank: ExpertRank, Account: "anthropic", ToolAccountID: 1, Tool: "claude-code"},
	}
	accounts := map[string]QuotaAccount{
		SubscriptionKey(1, "anthropic"): {
			Provider: "anthropic",
			Now:      now,
			Scopes: map[string]QuotaAccount{
				"":       {Quotas: map[string]float64{"week": u30}, Now: now},
				"opus":   {Quotas: map[string]float64{"week": u40}, Now: now},
				"sonnet": {Quotas: map[string]float64{"week": u20}, Now: now},
			},
		},
	}
	windows := map[string][]QuotaWindow{
		SubscriptionKey(1, "anthropic"): {
			{ToolAccountID: 1, Scope: "", WindowName: "week", Utilization: &u30, MeasuredAt: now},
			{ToolAccountID: 1, Scope: "opus", WindowName: "week", Utilization: &u40, MeasuredAt: now},
			{ToolAccountID: 1, Scope: "sonnet", WindowName: "week", Utilization: &u20, MeasuredAt: now},
		},
	}
	arb := NewDefaultArbiter()
	for label, list := range map[string][]AvailableModel{"forward": models, "reversed": reverseModels(models)} {
		if got := servingIDs(arb.LevelWinners(list, accounts), ExpertRank); !slices.Equal(got, []string{"claude-opus-5-5"}) {
			t.Errorf("%s LevelWinners = %v, want single winner [claude-opus-5-5]", label, got)
		}
		choice := arb.Choose(list, accounts, ExpertRank, nil)
		if choice == nil || choice.Model.ID != "claude-opus-5-5" {
			t.Fatalf("%s Choose = %+v, want claude-opus-5-5", label, choice)
		}
		switched := arb.ChooseCreditSwitchTarget(list, accounts, windows, nil, ExpertRank, UnavailableCauseExhausted, now)
		if switched == nil || switched.Model.ID != "claude-opus-5-5" {
			t.Fatalf("%s ChooseCreditSwitchTarget = %+v, want claude-opus-5-5", label, switched)
		}
		panel := arb.EvaluateLevelCandidates(list, nil, nil, accounts, ExpertRank, choice, nil)
		if len(panel) != 1 || panel[0].ModelID != "claude-opus-5-5" || !panel[0].Selected {
			t.Fatalf("%s panel = %+v, want single selected claude-opus-5-5", label, panel)
		}
	}
}

func TestOpusSublimitFullSonnetServes(t *testing.T) {
	t.Cleanup(func() { LoadInstanceModels(fstest.MapFS{}) })
	_, problems := LoadInstanceModels(fstest.MapFS{
		"claude-code.json": &fstest.MapFile{Data: []byte(`{"provider":"anthropic","models":[
			{"model":"claude-opus-5-5","effort":"high","level":"expert"},
			{"model":"claude-sonnet-5-5","effort":"medium","level":"expert"}
		]}`)},
	})
	if len(problems) != 0 {
		t.Fatalf("LoadInstanceModels problems: %v", problems)
	}
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	u30, u100, u20 := 30.0, 100.0, 20.0
	models := []AvailableModel{
		{ID: "claude-opus-5-5", Effort: "high", Rank: ExpertRank, Account: "anthropic", ToolAccountID: 1, Tool: "claude-code"},
		{ID: "claude-sonnet-5-5", Effort: "medium", Rank: ExpertRank, Account: "anthropic", ToolAccountID: 1, Tool: "claude-code"},
	}
	accounts := map[string]QuotaAccount{
		SubscriptionKey(1, "anthropic"): {
			Provider: "anthropic",
			Now:      now,
			Scopes: map[string]QuotaAccount{
				"":       {Quotas: map[string]float64{"week": u30}, Now: now},
				"opus":   {Quotas: map[string]float64{"week": u100}, Now: now},
				"sonnet": {Quotas: map[string]float64{"week": u20}, Now: now},
			},
		},
	}
	windows := map[string][]QuotaWindow{
		SubscriptionKey(1, "anthropic"): {
			{ToolAccountID: 1, Scope: "", WindowName: "week", Utilization: &u30, MeasuredAt: now},
			{ToolAccountID: 1, Scope: "opus", WindowName: "week", Utilization: &u100, MeasuredAt: now},
			{ToolAccountID: 1, Scope: "sonnet", WindowName: "week", Utilization: &u20, MeasuredAt: now},
		},
	}
	arb := NewDefaultArbiter()
	for label, list := range map[string][]AvailableModel{"forward": models, "reversed": reverseModels(models)} {
		if got := servingIDs(arb.LevelWinners(list, accounts), ExpertRank); !slices.Equal(got, []string{"claude-sonnet-5-5"}) {
			t.Errorf("%s LevelWinners = %v, want [claude-sonnet-5-5]", label, got)
		}
		choice := arb.Choose(list, accounts, ExpertRank, nil)
		if choice == nil || choice.Model.ID != "claude-sonnet-5-5" || arb.IsSaturatedModel(choice.Model, accounts) {
			t.Fatalf("%s Choose = %+v, want unsaturated claude-sonnet-5-5", label, choice)
		}
		fallback := arb.Fallback(list, accounts, AdvancedRank, nil)
		if fallback == nil || fallback.Model.ID != "claude-sonnet-5-5" {
			t.Fatalf("%s Fallback = %+v, want claude-sonnet-5-5", label, fallback)
		}
		switched := arb.ChooseCreditSwitchTarget(list, accounts, windows, nil, ExpertRank, UnavailableCauseExhausted, now)
		if switched == nil || switched.Model.ID != "claude-sonnet-5-5" {
			t.Fatalf("%s ChooseCreditSwitchTarget = %+v, want claude-sonnet-5-5", label, switched)
		}
		panel := arb.EvaluateLevelCandidates(list, nil, nil, accounts, ExpertRank, choice, nil)
		if len(panel) != 1 || panel[0].ModelID != "claude-sonnet-5-5" || !panel[0].Selected || panel[0].Saturated {
			t.Fatalf("%s panel = %+v, want single selected unsaturated claude-sonnet-5-5", label, panel)
		}
	}

	// Whole account full: slot still keeps the grid winner (saturated) instead of dropping everything.
	allFull := map[string]QuotaAccount{
		SubscriptionKey(1, "anthropic"): {
			Provider: "anthropic",
			Now:      now,
			Scopes: map[string]QuotaAccount{
				"": {Quotas: map[string]float64{"week": u100}, Now: now},
			},
		},
	}
	if choice := arb.Choose(reverseModels(models), allFull, ExpertRank, nil); choice == nil || choice.Model.ID != "claude-opus-5-5" {
		t.Fatalf("all full Choose = %+v, want saturated claude-opus-5-5", choice)
	}
}

func TestOwnerChoiceSublimitFullFallsBackToAnotherTool(t *testing.T) {
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	used30, used40, used100, used20 := 30.0, 40.0, 100.0, 20.0
	catalog := []AvailableModel{
		{ID: "claude-opus-5-5", Rank: ExpertRank, Account: "anthropic", ToolAccountID: 1, Tool: "claude-code"},
		{ID: "claude-sonnet-5-5", Rank: ExpertRank, Account: "anthropic", ToolAccountID: 1, Tool: "opencode"},
	}
	choices := []LevelModelChoice{
		{Tool: "claude-code", Provider: "anthropic", LevelRank: ExpertRank, ModelID: "claude-opus-5-5"},
	}
	opusRoom := map[string]QuotaAccount{
		SubscriptionKey(1, "anthropic"): {
			Provider: "anthropic",
			Now:      now,
			Scopes: map[string]QuotaAccount{
				"":       {Quotas: map[string]float64{"week": used30}, Now: now},
				"opus":   {Quotas: map[string]float64{"week": used40}, Now: now},
				"sonnet": {Quotas: map[string]float64{"week": used20}, Now: now},
			},
		},
	}
	opusFull := map[string]QuotaAccount{
		SubscriptionKey(1, "anthropic"): {
			Provider: "anthropic",
			Now:      now,
			Scopes: map[string]QuotaAccount{
				"":       {Quotas: map[string]float64{"week": used30}, Now: now},
				"opus":   {Quotas: map[string]float64{"week": used100}, Now: now},
				"sonnet": {Quotas: map[string]float64{"week": used20}, Now: now},
			},
		},
	}
	arb := NewDefaultArbiter()

	if chosen := arb.Choose(ApplyLevelChoices(catalog, choices, nil), opusRoom, ExpertRank, nil); chosen == nil || chosen.Model.ID != "claude-opus-5-5" || chosen.Model.Tool != "claude-code" {
		t.Fatalf("opus room Choose = %+v, want owner choice claude-opus-5-5 on claude-code", chosen)
	}

	for label, list := range map[string][]AvailableModel{"forward": catalog, "reversed": reverseModels(catalog)} {
		applied := ApplyLevelChoices(list, choices, nil)
		if got := servingIDs(arb.LevelWinners(applied, opusFull), ExpertRank); !slices.Equal(got, []string{"claude-sonnet-5-5"}) {
			t.Errorf("%s LevelWinners = %v, want [claude-sonnet-5-5]", label, got)
		}
		picked := arb.Choose(applied, opusFull, ExpertRank, nil)
		if picked == nil || picked.Model.ID != "claude-sonnet-5-5" || picked.Model.Tool != "opencode" {
			t.Fatalf("%s Choose = %+v, want claude-sonnet-5-5 on opencode", label, picked)
		}
		panel := arb.EvaluateLevelCandidates(list, choices, nil, opusFull, ExpertRank, picked, nil)
		if len(panel) != 1 || panel[0].ModelID != "claude-sonnet-5-5" || panel[0].Tool != "opencode" || !panel[0].Selected || panel[0].Saturated {
			t.Fatalf("%s panel = %+v, want single selected unsaturated claude-sonnet-5-5 on opencode", label, panel)
		}
	}
}

func TestArbitrationIsIndependentOfInputOrder(t *testing.T) {
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	u20 := 20.0
	base := []AvailableModel{
		{ID: "gemini-4-neon-xhigh", Rank: ExpertRank, Account: "google", ToolAccountID: 10, Tool: "gemini"},
		{ID: "gemini-4-carbon-high", Rank: ExpertRank, Account: "google", ToolAccountID: 10, Tool: "gemini"},
		{ID: "claude-opus-5-5", Rank: ExpertRank, Account: "google", ToolAccountID: 10, Tool: "gemini"},
		{ID: "gpt-6.3-astra", Rank: ExpertRank, Account: "openai", ToolAccountID: 10, Tool: "codex"},
		{ID: "gpt-6.2-astra", Rank: ExpertRank, Account: "openai", ToolAccountID: 10, Tool: "codex"},
		{ID: "gpt-6.3-astra", Rank: ExpertRank, Account: "openai", ToolAccountID: 2, Tool: "codex"},
		{ID: "gpt-6.2-astra", Rank: ExpertRank, Account: "openai", ToolAccountID: 2, Tool: "codex"},
		{ID: "gemini-4-neon-high", Rank: AdvancedRank, Account: "google", ToolAccountID: 10, Tool: "gemini"},
		{ID: "claude-sonnet-5-5", Rank: AdvancedRank, Account: "google", ToolAccountID: 10, Tool: "gemini"},
	}
	accounts := map[string]QuotaAccount{
		SubscriptionKey(10, "google"): {
			Provider: "google",
			Now:      now,
			Scopes: map[string]QuotaAccount{
				"gemini":     {Quotas: map[string]float64{"week": u20}, Now: now},
				"claude-gpt": {Quotas: map[string]float64{"week": u20}, Now: now},
			},
		},
		SubscriptionKey(10, "openai"): {Provider: "openai", Quotas: map[string]float64{"week": u20}, Now: now},
		SubscriptionKey(2, "openai"):  {Provider: "openai", Quotas: map[string]float64{"week": u20}, Now: now},
	}
	windows := map[string][]QuotaWindow{
		SubscriptionKey(10, "google"): {
			{ToolAccountID: 10, Scope: "gemini", WindowName: "week", Utilization: &u20, MeasuredAt: now},
			{ToolAccountID: 10, Scope: "claude-gpt", WindowName: "week", Utilization: &u20, MeasuredAt: now},
		},
		SubscriptionKey(10, "openai"): {{ToolAccountID: 10, Scope: "", WindowName: "week", Utilization: &u20, MeasuredAt: now}},
		SubscriptionKey(2, "openai"):  {{ToolAccountID: 2, Scope: "", WindowName: "week", Utilization: &u20, MeasuredAt: now}},
	}
	arb := NewDefaultArbiter()
	arb.LastLaunch = LastLaunchByProvider([]ProviderLastLaunch{
		{Provider: "openai", AccountID: 2, Model: "gpt-6.3-astra", At: now.Add(-10 * time.Minute)},
		{Provider: "google", AccountID: 10, Model: "gemini-4-neon-xhigh", At: now.Add(-5 * time.Minute)},
	})

	// Never launched: openai account 10 and google account 10 claude-gpt; same ID (10), "claude-gpt" vs "": "" < "claude-gpt" (or openai < google).
	wantChoice := arb.Choose(base, accounts, ExpertRank, nil)
	if wantChoice == nil {
		t.Fatal("expected a winner")
	}
	wantFB := arb.Fallback(base, accounts, StandardRank, nil)
	wantSW := arb.ChooseCreditSwitchTarget(base, accounts, windows, nil, ExpertRank, UnavailableCauseExhausted, now)
	if wantSW == nil || wantSW.Model.DecisionKey() != wantChoice.Model.DecisionKey() || wantSW.Model.ID != wantChoice.Model.ID {
		t.Fatalf("credit switch %+v != launch choice %+v", wantSW, wantChoice)
	}
	wantPanel := arb.EvaluateLevelCandidates(base, nil, nil, accounts, ExpertRank, wantChoice, nil)
	if len(wantPanel) == 0 || wantPanel[0].ModelID != wantChoice.Model.LevelID() || wantPanel[0].ToolAccountID != wantChoice.Model.ToolAccountID {
		t.Fatalf("panel leader %+v != launch choice %+v", wantPanel, wantChoice)
	}

	orders := [][]AvailableModel{reverseModels(base)}
	for shift := 1; shift < len(base); shift++ {
		rot := make([]AvailableModel, 0, len(base))
		rot = append(rot, base[shift:]...)
		rot = append(rot, base[:shift]...)
		orders = append(orders, rot, reverseModels(rot))
	}
	for idx, perm := range orders {
		gotChoice := arb.Choose(perm, accounts, ExpertRank, nil)
		if gotChoice == nil || gotChoice.Model.ID != wantChoice.Model.ID || gotChoice.Model.Tool != wantChoice.Model.Tool || gotChoice.Model.ToolAccountID != wantChoice.Model.ToolAccountID {
			t.Fatalf("order %d: Choose = %+v, want %+v", idx, gotChoice, wantChoice)
		}
		gotFB := arb.Fallback(perm, accounts, StandardRank, nil)
		if gotFB == nil || gotFB.Model.ID != wantFB.Model.ID || gotFB.Model.Tool != wantFB.Model.Tool || gotFB.Model.ToolAccountID != wantFB.Model.ToolAccountID {
			t.Fatalf("order %d: Fallback = %+v, want %+v", idx, gotFB, wantFB)
		}
		gotSW := arb.ChooseCreditSwitchTarget(perm, accounts, windows, nil, ExpertRank, UnavailableCauseExhausted, now)
		if gotSW == nil || gotSW.Model.ID != wantSW.Model.ID || gotSW.Model.Tool != wantSW.Model.Tool || gotSW.Model.ToolAccountID != wantSW.Model.ToolAccountID {
			t.Fatalf("order %d: ChooseCreditSwitchTarget = %+v, want %+v", idx, gotSW, wantSW)
		}
		gotPanel := arb.EvaluateLevelCandidates(perm, nil, nil, accounts, ExpertRank, gotChoice, nil)
		if len(gotPanel) != len(wantPanel) {
			t.Fatalf("order %d: panel len = %d, want %d", idx, len(gotPanel), len(wantPanel))
		}
		for i := range wantPanel {
			if gotPanel[i].ToolAccountID != wantPanel[i].ToolAccountID || gotPanel[i].ModelID != wantPanel[i].ModelID || gotPanel[i].Tool != wantPanel[i].Tool {
				t.Fatalf("order %d: panel[%d] = %+v, want %+v", idx, i, gotPanel[i], wantPanel[i])
			}
		}
	}
}
