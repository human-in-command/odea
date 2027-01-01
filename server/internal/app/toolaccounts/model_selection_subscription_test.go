package toolaccounts

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	toolaccountsports "odea/server/internal/ports/toolaccounts"
	"odea/shared/apiv3"
)

type stubModelSelectionQuotasRepo struct {
	*lot1aOrchRepo
	openSessions []domain.ArbitrationSession
}

func (r *stubModelSelectionQuotasRepo) ListOpenSessionsForArbitration(context.Context, int64) ([]domain.ArbitrationSession, error) {
	return r.openSessions, nil
}

func TestModelSelectionSessionCountsAndThresholdPerSubscription(t *testing.T) {
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	accA, accB, accC := int64(101), int64(102), int64(103)
	util75 := 75.0
	resetSoon := now.Add(2 * time.Hour)
	accounts := []domain.ToolAccount{
		{ID: accA, Provider: "anthropic", Label: "Claude Max"},
		{ID: accB, Provider: "anthropic", Label: "Anthropic API"},
		{ID: accC, Provider: "anthropic", Label: "Anthropic Team"},
	}
	quotas := []domain.QuotaWindow{
		{ToolAccountID: accA, Scope: "", WindowName: "5h", Utilization: &util75, ResetsAt: &resetSoon, MeasuredAt: now},
		{ToolAccountID: accB, Scope: "", WindowName: "5h", Utilization: &util75, ResetsAt: &resetSoon, MeasuredAt: now},
		{ToolAccountID: accC, Scope: "", WindowName: "5h", Utilization: &util75, ResetsAt: &resetSoon, MeasuredAt: now},
	}
	insts := []domain.Installation{
		{ID: 1, MachineID: 10, Tool: "claude-code", ToolAccountID: &accA},
		{ID: 2, MachineID: 20, Tool: "claude-code", ToolAccountID: &accB},
		{ID: 3, MachineID: 30, Tool: "claude-code", ToolAccountID: &accC},
	}
	recent := now.Add(-30 * time.Second)
	warm := now.Add(-10 * time.Minute)
	open := []domain.ArbitrationSession{
		{SessionID: 1, Adapter: "claude-code", MachineID: 10, ToolAccountID: &accA, StartedAt: recent},
		{SessionID: 2, Adapter: "claude-code", MachineID: 10, ToolAccountID: &accA, StartedAt: recent},
		{SessionID: 3, Adapter: "claude-code", MachineID: 10, ToolAccountID: &accA, StartedAt: recent},
		{SessionID: 4, Adapter: "claude-code", MachineID: 10, ToolAccountID: &accA, StartedAt: recent},
		{SessionID: 5, Adapter: "claude-code", MachineID: 20, StartedAt: warm}, // legacy idle -> B
	}

	qRepo := &stubModelSelectionQuotasRepo{lot1aOrchRepo: &lot1aOrchRepo{}, openSessions: open}
	svc := NewService(nil, Stores{Quotas: qRepo}, nil, nil, nil, ports.NewFakeClock(now))

	st := svc.buildUIToolAccountsState(context.Background(), 7, toolaccountsports.OwnerToolAccountData{
		Accounts:      accounts,
		Quotas:        quotas,
		Installations: insts,
	}, now)

	byID := make(map[int64]ToolAccountView, len(st.accViews))
	for _, v := range st.accViews {
		byID[v.Account.ID] = v
	}
	if byID[accA].ActiveSessions != 4 || byID[accA].IdleSessions != 0 {
		t.Fatalf("accA counts = (%d active, %d idle), want (4, 0)", byID[accA].ActiveSessions, byID[accA].IdleSessions)
	}
	if byID[accB].ActiveSessions != 0 || byID[accB].IdleSessions != 1 {
		t.Fatalf("accB counts = (%d active, %d idle), want (0, 1)", byID[accB].ActiveSessions, byID[accB].IdleSessions)
	}
	if byID[accC].ActiveSessions != 0 || byID[accC].IdleSessions != 0 {
		t.Fatalf("accC counts = (%d active, %d idle), want (0, 0)", byID[accC].ActiveSessions, byID[accC].IdleSessions)
	}
	// A has 4 active Anthropic sessions -> PreventiveThreshold5h drops below 75% so A is in "preventive"
	// while B (0 active, 1 idle) and C (0 active, 0 idle) stay "ok" at the same 75% 5h utilization.
	if byID[accA].State != "preventive" {
		t.Fatalf("accA state = %q, want preventive with 4 active sessions at 75%%", byID[accA].State)
	}
	if byID[accB].State != "ok" || byID[accC].State != "ok" {
		t.Fatalf("sibling states = (B=%q, C=%q), want both ok", byID[accB].State, byID[accC].State)
	}
}

func TestModelSelectionSingleSubscriptionParity(t *testing.T) {
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	accA := int64(201)
	accounts := []domain.ToolAccount{{ID: accA, Provider: "google", Label: "Google"}}
	recent := now.Add(-30 * time.Second)
	open := []domain.ArbitrationSession{
		{SessionID: 10, Adapter: "gemini", MachineID: 1, StartedAt: recent},
	}
	qRepo := &stubModelSelectionQuotasRepo{lot1aOrchRepo: &lot1aOrchRepo{}, openSessions: open}
	svc := NewService(nil, Stores{Quotas: qRepo}, nil, nil, nil, ports.NewFakeClock(now))

	st := svc.buildUIToolAccountsState(context.Background(), 7, toolaccountsports.OwnerToolAccountData{
		Accounts: accounts,
	}, now)
	if len(st.accViews) != 1 || st.accViews[0].ActiveSessions != 1 || st.accViews[0].IdleSessions != 0 {
		t.Fatalf("single subscription views = %+v, want 1 active session", st.accViews)
	}
}

type idleKeyUsage struct{}

func (idleKeyUsage) ListOwnerKeyUsage(context.Context, int64, []int64, time.Time, time.Time) ([]domain.UsageScreenSessionInput, map[int64]bool, error) {
	return nil, nil, nil
}

func TestModelSelectionKeepsAFullWindowOverAKeyEstimate(t *testing.T) {
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	key := domain.ToolAccount{
		ID: 301, Provider: "anthropic", Label: "Work key", Type: domain.AccountTypeAPI, BillingTier: domain.BillingTierPaid,
		UnusedCredit: apiv3.UnusedCreditLost, CreditPerMonthUSD: 100, CreditRenewsOn: "2027-01-01",
	}
	full, until := 100.0, now.Add(time.Hour)
	for name, held := range map[string]domain.QuotaWindow{
		"refusal": {WindowName: "5h", Source: domain.QuotaSourceBackoff},
		"measure": {WindowName: "credit", Used: &full, Limit: &full},
	} {
		held.ToolAccountID, held.Utilization, held.ResetsAt, held.MeasuredAt = key.ID, &full, &until, now
		svc := NewService(nil, Stores{
			Quotas:    &stubModelSelectionQuotasRepo{lot1aOrchRepo: &lot1aOrchRepo{}},
			KeyCredit: &shared.KeyCredit{Usage: idleKeyUsage{}},
		}, nil, nil, nil, ports.NewFakeClock(now))

		state := svc.buildUIToolAccountsState(context.Background(), 7, toolaccountsports.OwnerToolAccountData{
			Accounts: []domain.ToolAccount{key},
			Quotas:   []domain.QuotaWindow{held},
		}, now)

		account := state.quotaAccounts[domain.SubscriptionKey(key.ID, key.Provider)]
		if !account.IsSaturated() {
			t.Fatalf("%s: key read as %+v, want full", name, account)
		}
	}
}
