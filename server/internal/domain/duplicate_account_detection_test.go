package domain

import (
	"encoding/json"
	"testing"
	"time"
)

func TestAccountKeyLocality(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name      string
		key       string
		machines  []string
		main      string
		wantStab  bool
		wantLocal string
	}{
		{"empty key", "", []string{"nomade"}, "", false, ""},
		{"machine fallback key", "openai:machine:desk", []string{"desk"}, "", false, "desk"},
		{"default key", "xai:default", []string{"desk"}, "", false, ""},
		{"legacy ancien key", "anthropic:ancien:1", []string{"desk"}, "", false, ""},
		{"per-installation antigravity uuid", "google:antigravity:656cdafc-7e44-408f-99a0-dc1239333f6c", []string{"nomade"}, "", false, "nomade"},
		{"per-installation antigravity main machine", "google:antigravity:656cdafc-7e44-408f-99a0-dc1239333f6c", []string{"nomade", "sentinel"}, "nomade", false, "nomade"},
		{"shared user digest antigravity", "google:antigravity:user:a1b2c3d4e5f60708", []string{"nomade", "sentinel"}, "", true, ""},
		{"shared anthropic org+account uuids", "anthropic:11111111-1111-1111-1111-111111111111:22222222-2222-2222-2222-222222222222", []string{"nomade"}, "", true, ""},
		{"shared openai account", "openai:account:acct-1", []string{"nomade"}, "", true, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			stable, localTo := AccountKeyLocality(tc.key, tc.machines, tc.main)
			gotLocal := ""
			if localTo != nil {
				gotLocal = *localTo
			}
			if stable != tc.wantStab || gotLocal != tc.wantLocal {
				t.Fatalf("AccountKeyLocality(%q) = (stable=%v, local=%q), want (%v, %q)", tc.key, stable, gotLocal, tc.wantStab, tc.wantLocal)
			}
		})
	}
}

func TestMergeAndRemoveAccountMachineCapabilities(t *testing.T) {
	t.Parallel()
	target := []byte(`{"main":"sentinel","machines":{"sentinel":{"key":"k1","tools":["gemini"],"state":"confirmed"}}}`)
	source := []byte(`{"machines":{"nomade":{"key":"k2","tools":["gemini"],"state":"detected"},"sentinel":{"key":"old","tools":[],"state":"detected"}}}`)
	merged := MergeAccountMachineCapabilities(target, source)
	stored := ReadCapabilities(merged)
	if _, ok := stored.Machines["nomade"]; !ok {
		t.Fatalf("expected nomade merged into target machines: %s", merged)
	}
	if _, ok := stored.Machines["sentinel"]; !ok {
		t.Fatalf("expected sentinel kept in target machines: %s", merged)
	}
	var sEntry storedDeclaringMachine
	if err := json.Unmarshal(stored.Machines["sentinel"], &sEntry); err != nil || sEntry.Key != "k1" {
		t.Fatalf("target machine entry must not be overwritten: %s (%v)", stored.Machines["sentinel"], err)
	}

	removed := RemoveMachineFromAccountCapabilities(merged, "sentinel")
	after := ReadCapabilities(removed)
	if _, ok := after.Machines["sentinel"]; ok {
		t.Fatalf("expected sentinel removed: %s", removed)
	}
	if _, ok := after.Machines["nomade"]; !ok || after.Main != "" {
		t.Fatalf("expected nomade preserved and main cleared: %s", removed)
	}
}

func TestDetectDuplicateAccounts(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 26, 22, 0, 0, 0, time.UTC)
	resetWeekA := now.Add(11 * time.Hour)
	resetWeekAJitter := resetWeekA.Add(45 * time.Second)
	reset5hA := now.Add(4 * time.Hour)
	resetWeekOther := now.Add(36 * time.Hour)

	t.Run("detects duplicate per-installation accounts with matching resets_at", func(t *testing.T) {
		got := DetectDuplicateAccounts([]DuplicateAccountCandidate{
			{
				ID: 10, OwnerUserID: 1, Provider: "google", Key: "google:antigravity:11111111-1111-1111-1111-111111111111",
				EffectiveTier: BillingTierPaid, StableIdentifier: false, Machines: []string{"sentinel"}, MachineConfirmed: true,
				Quotas: []DuplicateQuotaWindow{
					{Scope: "gemini", Window: "week", ResetsAt: &resetWeekA},
					{Scope: "gemini", Window: "5h", ResetsAt: &reset5hA},
				},
			},
			{
				ID: 11, OwnerUserID: 1, Provider: "google", Key: "google:antigravity:22222222-2222-2222-2222-222222222222",
				EffectiveTier: BillingTierPaid, StableIdentifier: false, Machines: []string{"nomade"}, MachineConfirmed: false,
				Quotas: []DuplicateQuotaWindow{
					{Scope: "gemini", Window: "week", ResetsAt: &resetWeekAJitter},
				},
			},
		}, now)
		if len(got) != 1 || got[0].SourceID != 11 || got[0].TargetID != 10 || got[0].MatchedScope != "gemini" || got[0].MatchedWindow != "week" {
			t.Fatalf("unexpected suggestions: %+v", got)
		}
	})

	t.Run("prefers stable-identified account as target when migrating", func(t *testing.T) {
		got := DetectDuplicateAccounts([]DuplicateAccountCandidate{
			{
				ID: 10, OwnerUserID: 1, Provider: "google", Key: "google:antigravity:11111111-1111-1111-1111-111111111111",
				EffectiveTier: BillingTierPaid, StableIdentifier: false, Machines: []string{"nomade"}, MachineConfirmed: true,
				Quotas: []DuplicateQuotaWindow{{Scope: "gemini", Window: "week", ResetsAt: &resetWeekA}},
			},
			{
				ID: 20, OwnerUserID: 1, Provider: "google", Key: "google:antigravity:user:abcdef0123456789",
				EffectiveTier: BillingTierPaid, StableIdentifier: true, Machines: []string{"sentinel"}, MachineConfirmed: true,
				Quotas: []DuplicateQuotaWindow{{Scope: "gemini", Window: "week", ResetsAt: &resetWeekA}},
			},
		}, now)
		if len(got) != 1 || got[0].SourceID != 10 || got[0].TargetID != 20 {
			t.Fatalf("expected legacy account 10 suggested onto stable account 20, got %+v", got)
		}
	})

	t.Run("preserves legitimate distinct accounts", func(t *testing.T) {
		cases := map[string][]DuplicateAccountCandidate{
			"two distinct stable identifiers even with matching resets": {
				{
					ID: 1, OwnerUserID: 1, Provider: "google", Key: "google:antigravity:user:aaaa",
					EffectiveTier: BillingTierPaid, StableIdentifier: true, Machines: []string{"nomade"},
					Quotas: []DuplicateQuotaWindow{{Scope: "gemini", Window: "week", ResetsAt: &resetWeekA}},
				},
				{
					ID: 2, OwnerUserID: 1, Provider: "google", Key: "google:antigravity:user:bbbb",
					EffectiveTier: BillingTierPaid, StableIdentifier: true, Machines: []string{"sentinel"},
					Quotas: []DuplicateQuotaWindow{{Scope: "gemini", Window: "week", ResetsAt: &resetWeekA}},
				},
			},
			"divergent resets_at": {
				{
					ID: 1, OwnerUserID: 1, Provider: "google", Key: "google:antigravity:11111111-1111-1111-1111-111111111111",
					EffectiveTier: BillingTierPaid, StableIdentifier: false, Machines: []string{"nomade"},
					Quotas: []DuplicateQuotaWindow{{Scope: "gemini", Window: "week", ResetsAt: &resetWeekA}},
				},
				{
					ID: 2, OwnerUserID: 1, Provider: "google", Key: "google:antigravity:22222222-2222-2222-2222-222222222222",
					EffectiveTier: BillingTierPaid, StableIdentifier: false, Machines: []string{"sentinel"},
					Quotas: []DuplicateQuotaWindow{{Scope: "gemini", Window: "week", ResetsAt: &resetWeekOther}},
				},
			},
			"conflicting secondary window despite matching week": {
				{
					ID: 1, OwnerUserID: 1, Provider: "google", Key: "google:antigravity:11111111-1111-1111-1111-111111111111",
					EffectiveTier: BillingTierPaid, StableIdentifier: false, Machines: []string{"nomade"},
					Quotas: []DuplicateQuotaWindow{
						{Scope: "gemini", Window: "week", ResetsAt: &resetWeekA},
						{Scope: "gemini", Window: "5h", ResetsAt: &reset5hA},
					},
				},
				{
					ID: 2, OwnerUserID: 1, Provider: "google", Key: "google:antigravity:22222222-2222-2222-2222-222222222222",
					EffectiveTier: BillingTierPaid, StableIdentifier: false, Machines: []string{"sentinel"},
					Quotas: []DuplicateQuotaWindow{
						{Scope: "gemini", Window: "week", ResetsAt: &resetWeekA},
						{Scope: "gemini", Window: "5h", ResetsAt: &resetWeekOther},
					},
				},
			},
			"free tier accounts never suggested": {
				{
					ID: 1, OwnerUserID: 1, Provider: "google", Key: "google:antigravity:11111111-1111-1111-1111-111111111111",
					EffectiveTier: BillingTierFree, StableIdentifier: false, Machines: []string{"nomade"},
					Quotas: []DuplicateQuotaWindow{{Scope: "gemini", Window: "week", ResetsAt: &resetWeekA}},
				},
				{
					ID: 2, OwnerUserID: 1, Provider: "google", Key: "google:antigravity:22222222-2222-2222-2222-222222222222",
					EffectiveTier: BillingTierFree, StableIdentifier: false, Machines: []string{"sentinel"},
					Quotas: []DuplicateQuotaWindow{{Scope: "gemini", Window: "week", ResetsAt: &resetWeekA}},
				},
			},
			"different owners never suggested": {
				{
					ID: 1, OwnerUserID: 1, Provider: "google", Key: "google:antigravity:11111111-1111-1111-1111-111111111111",
					EffectiveTier: BillingTierPaid, StableIdentifier: false, Machines: []string{"nomade"},
					Quotas: []DuplicateQuotaWindow{{Scope: "gemini", Window: "week", ResetsAt: &resetWeekA}},
				},
				{
					ID: 2, OwnerUserID: 2, Provider: "google", Key: "google:antigravity:22222222-2222-2222-2222-222222222222",
					EffectiveTier: BillingTierPaid, StableIdentifier: false, Machines: []string{"sentinel"},
					Quotas: []DuplicateQuotaWindow{{Scope: "gemini", Window: "week", ResetsAt: &resetWeekA}},
				},
			},
			"untouched windows without resets_at never suggested": {
				{
					ID: 1, OwnerUserID: 1, Provider: "google", Key: "google:antigravity:11111111-1111-1111-1111-111111111111",
					EffectiveTier: BillingTierPaid, StableIdentifier: false, Machines: []string{"nomade"},
					Quotas: []DuplicateQuotaWindow{{Scope: "gemini", Window: "week", ResetsAt: nil}},
				},
				{
					ID: 2, OwnerUserID: 1, Provider: "google", Key: "google:antigravity:22222222-2222-2222-2222-222222222222",
					EffectiveTier: BillingTierPaid, StableIdentifier: false, Machines: []string{"sentinel"},
					Quotas: []DuplicateQuotaWindow{{Scope: "gemini", Window: "week", ResetsAt: nil}},
				},
			},
		}
		for name, input := range cases {
			if got := DetectDuplicateAccounts(input, now); len(got) != 0 {
				t.Errorf("%s: expected 0 suggestions, got %+v", name, got)
			}
		}
	})
}
