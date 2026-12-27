package orchestration

import (
	"strings"
	"testing"
	"time"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
)

func TestPanelSlotsListsEverySubscriptionQuotaAndLevel(t *testing.T) {
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	accA, accB := int64(10), int64(11)
	accounts := []domain.ToolAccount{
		{ID: accA, Provider: "anthropic", Type: domain.AccountTypeSubscription, Suspended: true},
		{ID: accB, Provider: "anthropic", Type: domain.AccountTypeSubscription},
	}
	insts := multiSubInstallations(accA, accB)
	b := buildMultiSubBoard(now, accounts, nil, insts)

	slots := b.panelSlots(insts, []LevelsPanelAccount{{ID: accB, Provider: "anthropic"}, {ID: accA, Provider: "anthropic"}}, b.panelModels(insts))

	ranks := len(domain.AllLevelRanks)
	if len(slots) != 2*ranks {
		t.Fatalf("slots = %d, want one per subscription and level (%d)", len(slots), 2*ranks)
	}
	filled := map[int64]int{}
	for i, s := range slots {
		wantAccount := []int64{accB, accA}[i/ranks]
		if s.AccountID != wantAccount || s.Rank != domain.AllLevelRanks[i%ranks] || s.QuotaKey != "" {
			t.Fatalf("slot %d = %+v, out of order", i, s)
		}
		if (s.Model == "") != (s.Source == domain.LevelSlotNone) {
			t.Fatalf("slot %d = %+v, source and model disagree", i, s)
		}
		if s.Model != "" {
			filled[s.AccountID]++
		}
	}
	if filled[accA] == 0 || filled[accA] != filled[accB] {
		t.Fatalf("filled slots by account = %v, a suspended subscription shows the same models", filled)
	}
}

func TestPanelSlotsOfTwoQuotaAccount(t *testing.T) {
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	const account, rank = int64(10), 30
	accounts := []domain.ToolAccount{{ID: account, Provider: "google", Type: domain.AccountTypeSubscription}}
	declared := []byte(`["gemini-4-neon-high","gemini-4-hydrogen-high","claude-sonnet-5-5"]`)
	insts := []domain.Installation{{
		Tool:         "gemini",
		Capabilities: append(append([]byte(`{"models":`), declared...), '}'),
		Accounts:     []domain.InstallationAccount{{ToolAccountID: account, Models: declared}},
	}}
	slotsAt := func(choices ...domain.LevelModelChoice) map[string]LevelsPanelSlot {
		b := buildMultiSubBoard(now, accounts, nil, insts)
		b.choices = choices
		out := map[string]LevelsPanelSlot{}
		for _, s := range b.panelSlots(insts, []LevelsPanelAccount{{ID: account, Provider: "google"}}, b.panelModels(insts)) {
			if s.Rank == rank {
				out[s.QuotaKey] = s
			}
		}
		return out
	}
	choice := func(quotaKey, model string, restored bool) domain.LevelModelChoice {
		return domain.LevelModelChoice{Tool: "gemini", Provider: "google", QuotaKey: quotaKey, LevelRank: rank, ModelID: model, Default: restored}
	}

	plain := slotsAt()
	if plain["gemini"].Model != "gemini-4-neon-high" || plain["claude-gpt"].Model != "claude-sonnet-5-5" {
		t.Fatalf("default slots = %+v, want one model of its own per quota", plain)
	}
	chosen := slotsAt(choice("gemini", "gemini-4-hydrogen-high", false))
	if chosen["gemini"].Model != "gemini-4-hydrogen-high" || chosen["gemini"].Source != domain.LevelSlotChoice {
		t.Fatalf("gemini slot = %+v, want the chosen model", chosen["gemini"])
	}
	if chosen["claude-gpt"].Model != "claude-sonnet-5-5" || chosen["claude-gpt"].Source != domain.LevelSlotDefault {
		t.Fatalf("claude-gpt slot = %+v, want the default model", chosen["claude-gpt"])
	}
	providerWide := choice("", "gemini-4-neon-high", false)
	if got := slotsAt(providerWide)["gemini"].Source; got != domain.LevelSlotChoice {
		t.Fatalf("source under a provider-wide choice = %q, want choice", got)
	}
	restored := slotsAt(choice("gemini", "", true), providerWide)["gemini"]
	if restored.Model != "gemini-4-neon-high" || restored.Source != domain.LevelSlotDefault {
		t.Fatalf("restored gemini slot = %+v, want the default model", restored)
	}
}

func TestPanelSlotsNameModelsAsTheSettingsDo(t *testing.T) {
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	const account = int64(10)
	accounts := []domain.ToolAccount{{ID: account, Provider: "google", Type: domain.AccountTypeSubscription}}
	for _, declared := range []string{
		`["claude-opus-5-5-medium"]`,
		`["gemini-4-neon-high","gemini-4-hydrogen-high","claude-sonnet-5-5","claude-opus-5-5-medium"]`,
	} {
		insts := []domain.Installation{{
			Tool:         "gemini",
			Capabilities: []byte(`{"models":` + declared + `}`),
			Accounts:     []domain.InstallationAccount{{ToolAccountID: account, Models: []byte(declared)}},
		}}
		slotsWith := func(choices ...domain.LevelModelChoice) ([]LevelsPanelSlot, map[string]bool) {
			b := buildMultiSubBoard(now, accounts, nil, insts)
			b.choices = choices
			b.models = shared.ResolveArbitrableModelsForAccounts(insts, accounts, choices, nil)
			models := b.panelModels(insts)
			listed := map[string]bool{}
			for _, m := range models {
				listed[m.Model] = true
			}
			return b.panelSlots(insts, []LevelsPanelAccount{{ID: account, Provider: "google"}}, models), listed
		}
		slots, listed := slotsWith()
		var opus LevelsPanelSlot
		for _, s := range slots {
			if s.Model != "" && !listed[s.Model] {
				t.Fatalf("%s: slot %+v names a model missing from %v", declared, s, listed)
			}
			if s.QuotaKey == "claude-gpt" && strings.HasPrefix(s.Model, "claude-opus") {
				opus = s
			}
		}
		if opus.Model != "claude-opus-5-5" || opus.Source != domain.LevelSlotDefault {
			t.Fatalf("%s: opus slot = %+v, want the settings identifier", declared, opus)
		}
		chosen, _ := slotsWith(domain.LevelModelChoice{
			Tool: "gemini", Provider: "google", QuotaKey: "claude-gpt", LevelRank: opus.Rank, ModelID: opus.Model,
		})
		for _, s := range chosen {
			if s.QuotaKey == "claude-gpt" && s.Rank == opus.Rank && (s.Model != opus.Model || s.Source != domain.LevelSlotChoice) {
				t.Fatalf("%s: chosen slot = %+v, want %s by choice", declared, s, opus.Model)
			}
		}
	}
}

func TestPanelSlotsTellAnEmptiedLevelFromAMissingModel(t *testing.T) {
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	const account, rank = int64(10), 40
	accounts := []domain.ToolAccount{{ID: account, Provider: "google", Type: domain.AccountTypeSubscription}}
	declared := []byte(`["gemini-4-neon-xhigh","claude-opus-5-5"]`)
	insts := []domain.Installation{{
		Tool:         "gemini",
		Capabilities: []byte(`{"models":["gemini-4-neon-xhigh","claude-opus-5-5"]}`),
		Accounts:     []domain.InstallationAccount{{ToolAccountID: account, Models: declared}},
	}}
	for _, quotaKey := range []string{"gemini", ""} {
		b := buildMultiSubBoard(now, accounts, nil, insts)
		b.choices = []domain.LevelModelChoice{{Tool: "gemini", Provider: "google", QuotaKey: quotaKey, LevelRank: rank}}
		for _, s := range b.panelSlots(insts, []LevelsPanelAccount{{ID: account, Provider: "google"}}, b.panelModels(insts)) {
			emptied := s.Rank == rank && (quotaKey == "" || s.QuotaKey == quotaKey)
			switch {
			case emptied && (s.Model != "" || s.Source != domain.LevelSlotChoice):
				t.Fatalf("choice on %q: slot = %+v, want emptied by choice", quotaKey, s)
			case !emptied && s.Model == "" && s.Source != domain.LevelSlotNone:
				t.Fatalf("choice on %q: slot = %+v, want none", quotaKey, s)
			}
		}
	}
}
