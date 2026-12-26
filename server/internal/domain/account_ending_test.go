package domain_test

import (
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func TestResolveLaunchAccountSkipsAndRefusesEnded(t *testing.T) {
	now := time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)
	endedAt := now.Add(-time.Hour)

	endedAcc := domain.ToolAccount{
		ID: 1, OwnerUserID: 10, Provider: "anthropic", Label: "Ended Pro",
		Type: domain.AccountTypeSubscription, Key: "anthropic:1", EndedAt: &endedAt, EndedBy: "owner",
	}
	activeAcc := domain.ToolAccount{
		ID: 2, OwnerUserID: 10, Provider: "anthropic", Label: "Active Max",
		Type: domain.AccountTypeSubscription, Key: "anthropic:2",
	}

	avail := true
	inst := domain.Installation{
		ID: 50, MachineID: 5, Tool: "claude",
		ToolAccountID: &endedAcc.ID,
		Accounts: []domain.InstallationAccount{
			{ToolAccountID: endedAcc.ID, Models: []byte(`["claude-sonnet-4-6"]`), Available: &avail, Status: "ready"},
			{ToolAccountID: activeAcc.ID, Models: []byte(`["claude-sonnet-4-6"]`), Available: &avail, Status: "ready"},
		},
	}

	res := domain.ResolveLaunchAccount(domain.LaunchAccountInput{
		Installation: inst,
		ModelID:      "claude-sonnet-4-6",
		Accounts:     []domain.ToolAccount{endedAcc, activeAcc},
		Now:          now,
	})
	if res.AccountID == nil || *res.AccountID != activeAcc.ID {
		t.Fatalf("ResolveLaunchAccount picked %v, want active account %d", res.AccountID, activeAcc.ID)
	}

	onlyEnded := domain.Installation{
		ID: 51, MachineID: 5, Tool: "claude",
		ToolAccountID: &endedAcc.ID,
		Accounts: []domain.InstallationAccount{
			{ToolAccountID: endedAcc.ID, Models: []byte(`["claude-sonnet-4-6"]`), Available: &avail, Status: "ready"},
		},
	}
	refRes := domain.ResolveLaunchAccount(domain.LaunchAccountInput{
		Installation: onlyEnded,
		ModelID:      "claude-sonnet-4-6",
		Accounts:     []domain.ToolAccount{endedAcc},
		Now:          now,
	})
	if refRes.Ended == nil || refRes.Ended.Code != apiv3.CodeAccountEnded {
		t.Fatalf("ResolveLaunchAccount on ended-only installation = %+v, want Ended refusal", refRes)
	}
}

func TestWithoutEndedInstallationsAndCreditTargets(t *testing.T) {
	now := time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)
	endedAt := now.Add(-time.Hour)

	acc1 := domain.ToolAccount{ID: 1, Provider: "anthropic", Label: "A1", Key: "a:1", EndedAt: &endedAt, EndedBy: "owner"}
	acc2 := domain.ToolAccount{ID: 2, Provider: "openai", Label: "O2", Key: "o:2"}
	accounts := []domain.ToolAccount{acc1, acc2}

	insts := []domain.Installation{
		{ID: 10, MachineID: 1, Tool: "claude", ToolAccountID: &acc1.ID},
		{ID: 11, MachineID: 1, Tool: "codex", ToolAccountID: &acc2.ID},
	}
	kept := domain.WithoutEndedInstallations(insts, accounts)
	if len(kept) != 1 || kept[0].ID != 11 {
		t.Fatalf("WithoutEndedInstallations = %+v, want only installation 11", kept)
	}

	ref, known := domain.CheckAccountNotEnded(acc1.ID, "claude", accounts)
	if !known || ref == nil || ref.Code != apiv3.CodeAccountEnded {
		t.Fatalf("CheckAccountNotEnded = (%+v, %v), want ended refusal", ref, known)
	}

	targets := domain.NewCreditTargets(
		accounts,
		insts,
		domain.SessionCreditAccount{Basis: domain.CreditBasisAccount, AccountID: acc2.ID, Provider: "openai"},
		nil,
		"",
		nil,
		domain.NewCreditBoard(accounts, nil, nil, now),
		now,
	)
	for _, a := range targets.Accounts {
		if a.ID == acc1.ID {
			t.Fatalf("NewCreditTargets kept ended account %d", acc1.ID)
		}
	}
}
