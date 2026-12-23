package worker

import (
	"context"
	"testing"
	"time"

	orchestrationapp "odea/server/internal/app/orchestration"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

func TestBuildQuotaAccountPreservesScopedSaturation(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	reset := now.Add(2 * time.Hour)
	wall := 100.0
	low := 20.0

	quotasByProv := map[string][]domain.QuotaWindow{
		"google": {
			{ToolAccountID: 1, Scope: "", WindowName: "5h", Utilization: &low, ResetsAt: &reset, MeasuredAt: now},
			{ToolAccountID: 1, Scope: "gemini", WindowName: "5h", Utilization: &wall, ResetsAt: &reset, MeasuredAt: now},
		},
		"anthropic": {
			{ToolAccountID: 2, Scope: "", WindowName: "5h", Utilization: &low, ResetsAt: &reset, MeasuredAt: now},
		},
	}

	qaMap := make(map[string]domain.QuotaAccount)
	for prov, windows := range quotasByProv {
		qaMap[prov] = orchestrationapp.BuildQuotaAccount(prov, windows, now)
	}
	googleQA := qaMap["google"]
	if !googleQA.IsSaturatedFor(domain.ScopesForModel("gemini", "gemini-4-neon", "google")) {
		t.Fatal("expected google/gemini scope to be saturated when scoped 5h window is at 100%")
	}

	// A scope whose windows were all reset is not read through another one.
	past := now.Add(-time.Hour)
	apart := orchestrationapp.BuildQuotaAccount("google", []domain.QuotaWindow{
		{ToolAccountID: 1, Scope: "gemini", WindowName: "5h", Utilization: &low, ResetsAt: &past, MeasuredAt: now},
		{ToolAccountID: 1, Scope: "claude-gpt", WindowName: "5h", Utilization: &wall, ResetsAt: &reset, MeasuredAt: now},
	}, now)
	if f, known := apart.FillingFor(domain.ScopesForModel("gemini", "gemini-4-neon", "google")); known {
		t.Fatalf("gemini filling = %v, want no reading", f)
	}

	arb := domain.NewDefaultArbiter()
	installations := []domain.Installation{
		{ID: 10, MachineID: 1, Tool: "gemini"},
		{ID: 11, MachineID: 1, Tool: "claude-code"},
	}
	inst, model := pickFailoverTarget(arb, domain.ShippedModels(), quotasByProv, nil, targetsLeaving("zai", nil, installations, nil, now), "zcode", domain.BasicRank, domain.UnavailableCauseExhausted, now)
	if inst == nil || inst.Tool != "claude-code" || model.ID == "" {
		t.Fatalf("expected failover to pick unsaturated claude-code instead of saturated gemini scope, got (%v, %q)", inst, model.ID)
	}
}

// targetsLeaving is what may take a session of unknown account that leaves provider.
func targetsLeaving(provider string, accounts []domain.ToolAccount, machine []domain.Installation, failures []domain.ProviderLaunchOutcome, now time.Time) domain.CreditTargets {
	source := domain.SessionCreditAccount{Provider: provider, Basis: domain.CreditBasisProvider}
	return domain.NewCreditTargets(accounts, machine, source, nil, domain.NewCreditBoard(accounts, nil, failures, now), now)
}

type fakeKVEphemeral struct {
	ports.PresenceStore
	ports.KVStore
	kv map[string][]byte
}

func (f *fakeKVEphemeral) SweepExpired(context.Context) (int64, error) { return 0, nil }

func (f *fakeKVEphemeral) SetKV(_ context.Context, key string, value []byte, _ time.Duration) error {
	if f.kv == nil {
		f.kv = make(map[string][]byte)
	}
	cp := make([]byte, len(value))
	copy(cp, value)
	f.kv[key] = cp
	return nil
}

func (f *fakeKVEphemeral) GetKV(_ context.Context, key string) ([]byte, bool, error) {
	v, ok := f.kv[key]
	return v, ok, nil
}

func (f *fakeKVEphemeral) GetAndDeleteKV(_ context.Context, key string) ([]byte, bool, error) {
	v, ok := f.kv[key]
	if ok {
		delete(f.kv, key)
	}
	return v, ok, nil
}

func TestCreditAlertEphemeralBacking(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	shared := &fakeKVEphemeral{}

	// Two Service instances (simulating restart) sharing the same ephemeral store.
	workerA := &Service{ephemeral: shared, creditAlertsSent: make(map[creditAlertKey]time.Time)}
	workerB := &Service{ephemeral: shared, creditAlertsSent: make(map[creditAlertKey]time.Time)}

	if !workerA.claimCreditAlertSlot(ctx, 42, 7, "anthropic", "2026-12-07T18:00:00Z", now) {
		t.Fatal("first claimCreditAlertSlot must succeed")
	}
	if workerB.claimCreditAlertSlot(ctx, 42, 7, "anthropic", "2026-12-07T18:00:00Z", now.Add(time.Minute)) {
		t.Fatal("second claimCreditAlertSlot after restart must be deduplicated via ephemeral store")
	}
	if !workerB.claimCreditAlertSlot(ctx, 42, 8, "anthropic", "2026-12-07T18:00:00Z", now.Add(time.Minute)) {
		t.Fatal("another thread must be told once too")
	}
	if !workerB.claimCreditAlertSlot(ctx, 42, 7, "anthropic", "2026-12-07T23:00:00Z", now.Add(time.Minute)) {
		t.Fatal("new reset window must be allowed")
	}

	// Nil ephemeral fallback for Service.
	workerLocal := &Service{creditAlertsSent: make(map[creditAlertKey]time.Time)}
	if !workerLocal.claimCreditAlertSlot(ctx, 99, 7, "google", "2026-12-07", now) {
		t.Fatal("local fallback first claim must succeed")
	}
	if workerLocal.claimCreditAlertSlot(ctx, 99, 7, "google", "2026-12-07", now.Add(time.Minute)) {
		t.Fatal("local fallback duplicate claim must fail")
	}
}

func TestPickFailoverTargetCrossPairJudgesAccount(t *testing.T) {
	now := time.Date(2026, 12, 7, 15, 0, 0, 0, time.UTC)
	orID, anID := int64(7), int64(8)
	accounts := []domain.ToolAccount{
		{ID: orID, Provider: "openrouter"},
		{ID: anID, Provider: "anthropic", ZDR: domain.ZDRMarkYes},
	}
	insts := []domain.Installation{
		{ID: 1, MachineID: 1, Tool: "claude-code", ToolAccountID: &orID},
		{ID: 2, MachineID: 1, Tool: "opencode", ToolAccountID: &anID},
	}
	catalog := []domain.AvailableModel{
		{ID: "claude-opus-5-5", Rank: domain.StandardRank, Account: "openrouter", Tool: "claude-code"},
		{ID: "some-model", Rank: domain.StandardRank, Account: "anthropic", Tool: "opencode"},
	}
	used := 10.0
	windows := map[string][]domain.QuotaWindow{
		"openrouter": {{WindowName: "day", Utilization: &used, MeasuredAt: now}},
		"anthropic":  {{WindowName: "5h", Utilization: &used, MeasuredAt: now}},
	}
	arb := domain.NewDefaultArbiter()

	// ClientZDR required: claude-code on its unmarked account is out, opencode on its
	// ZDR-marked account is the target — judged on accounts, not tool names.
	client := domain.ProjectMarks{ClientZDR: true}
	usableInsts := domain.InstallationsForProject(insts, accounts, client)
	inst, model := pickFailoverTarget(arb.ForProject(client, accounts), catalog, windows, nil, targetsLeaving("zai", accounts, usableInsts, nil, now), "zcode", domain.StandardRank, domain.UnavailableCauseExhausted, now)
	if inst == nil || inst.Tool != "opencode" || model.Account != "anthropic" {
		t.Fatalf("cross-pair failover target = (%v, %+v), want the opencode/anthropic pair", inst, model)
	}

	// A failing provider is the installation's account provider: Anthropic
	// failing takes opencode (native OpenRouter) out of play.
	var failures []domain.ProviderLaunchOutcome
	for i := 1; i <= domain.LaunchFailureThreshold; i++ {
		failures = append(failures, domain.ProviderLaunchOutcome{Provider: "anthropic", FinishedAt: now.Add(-time.Duration(i) * time.Minute)})
	}
	inst, _ = pickFailoverTarget(arb, catalog, windows, nil, targetsLeaving("zai", accounts, insts, failures, now), "zcode", domain.StandardRank, domain.UnavailableCauseExhausted, now)
	if inst == nil || inst.Tool == "opencode" {
		t.Fatalf("failover target with Anthropic failing = %v, want claude-code on OpenRouter", inst)
	}
}

func TestZDRPickFailoverTarget(t *testing.T) {
	now := time.Date(2026, 12, 7, 15, 0, 0, 0, time.UTC)
	customCatalog := []domain.AvailableModel{
		{ID: "gpt-5.3-codex", Rank: domain.StandardRank, Account: "openai", Tool: "codex"},
	}
	arb := domain.NewDefaultArbiter()
	insts := []domain.Installation{{ID: 1, MachineID: 10, Tool: "codex"}}
	used := 10.0
	windows := map[string][]domain.QuotaWindow{"openai": {{WindowName: "5h", Utilization: &used, MeasuredAt: now}}}
	pick := func(clientZDR bool) *domain.Installation {
		p := domain.ProjectMarks{ClientZDR: clientZDR}
		usable := domain.InstallationsForProject(insts, nil, p)
		inst, _ := pickFailoverTarget(arb.ForProject(p, nil), customCatalog, windows, nil, targetsLeaving("anthropic", nil, usable, nil, now), "claude-code", domain.StandardRank, domain.UnavailableCauseExhausted, now)
		return inst
	}
	if inst := pick(true); inst != nil {
		t.Fatalf("expected nil failover target when ClientZDR=true and only unmarked tool available, got %v", inst)
	}
	if inst := pick(false); inst == nil || inst.Tool != "codex" {
		t.Fatalf("expected codex failover target when ClientZDR=false, got %v", inst)
	}
}
