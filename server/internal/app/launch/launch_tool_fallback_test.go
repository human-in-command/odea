package launch

import (
	"context"
	"encoding/json"
	"slices"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type autoLaunchFallbackTestRepo struct {
	*turnFailureRepo
	ownerMachineID int64
	ownerUserID    int64
	refusals       []domain.LaunchRefusal
}

func (r *autoLaunchFallbackTestRepo) GetActionOwnership(_ context.Context, _ int64) (int64, int64, error) {
	return r.ownerMachineID, r.ownerUserID, nil
}

func (r *autoLaunchFallbackTestRepo) RecordLaunchRefusal(_ context.Context, refusal domain.LaunchRefusal) (domain.LaunchRefusal, error) {
	refusal.ID = int64(len(r.refusals) + 1)
	r.refusals = append(r.refusals, refusal)
	return refusal, nil
}

type ownerCheckedMachineRepo struct {
	ownerID  int64
	machines map[string]domain.Machine
}

func (r *ownerCheckedMachineRepo) GetMachineByOwnerAndName(_ context.Context, ownerID int64, name string) (domain.Machine, error) {
	if ownerID != r.ownerID {
		return domain.Machine{}, domain.ErrNotFound
	}
	if mach, ok := r.machines[name]; ok {
		return mach, nil
	}
	return domain.Machine{}, domain.ErrNotFound
}

func (r *ownerCheckedMachineRepo) ListMachines(_ context.Context, ownerID int64, _ bool) ([]domain.Machine, error) {
	if ownerID != r.ownerID {
		return nil, nil
	}
	out := make([]domain.Machine, 0, len(r.machines))
	for _, mach := range r.machines {
		out = append(out, mach)
	}
	return out, nil
}

func newAutoLaunchFallbackEnv(
	t *testing.T,
	ownerID int64,
	installations []domain.Installation,
	accounts []domain.ToolAccount,
	action domain.Action,
) (*Service, *autoLaunchFallbackTestRepo) {
	t.Helper()
	base := &lot1aOrchRepo{
		installations: installations,
		toolAccounts:  accounts,
		choices: []domain.InventoryChoice{
			{Kind: string(domain.ChoiceKindRoot), Key: "/srv", State: domain.ChoiceStateConfirmed},
			{Kind: string(domain.ChoiceKindTrustedRoot), Key: "/srv", State: domain.ChoiceStateConfirmed},
			{Kind: string(domain.ChoiceKindTool), Key: "claude-code", State: domain.ChoiceStateConfirmed},
			{Kind: string(domain.ChoiceKindTool), Key: "gemini", State: domain.ChoiceStateConfirmed},
			{Kind: string(domain.ChoiceKindTool), Key: "codex", State: domain.ChoiceStateConfirmed},
		},
	}
	spawnRepo := &spawnCatalogTestOrchRepo{
		lot1aOrchRepo: *base,
		actions:       map[int64]domain.Action{action.ID: action},
	}
	tfRepo := &turnFailureRepo{
		spawnCatalogTestOrchRepo: spawnRepo,
		wakeThread:               202,
		spawn:                    action,
	}
	repo := &autoLaunchFallbackTestRepo{
		turnFailureRepo: tfRepo,
		ownerMachineID:  10,
		ownerUserID:     ownerID,
	}
	machines := &ownerCheckedMachineRepo{
		ownerID: ownerID,
		machines: map[string]domain.Machine{
			"workstation": {ID: 10, OwnerUserID: ownerID, Name: "workstation"},
		},
	}
	baseSvc, _, _ := newSpawnCatalogTestEnv(installations, map[int64]domain.Thread{101: {ID: 101}}, nil)
	stores := turnFailureStores(tfRepo)
	stores.Actions = repo
	stores.LaunchRefusals = repo
	accountStores := turnFailureAccountStores(tfRepo)
	accountStores.Actions = repo
	svc := newTestService(
		spawnCatalogTestTx{},
		stores,
		accountStores,
		machines,
		&chainSessions{},
		baseSvc.messaging,
		&recordingEventBus{},
		&stubClock{now: time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC)},
	)
	return svc, repo
}

func TestReportActionResultAutoLaunchFallbackRetriesNextToolAndUpdatesPromptCache(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	installations := []domain.Installation{
		{
			ID: 1, MachineID: 10, Tool: "claude-code",
			Capabilities: []byte(`{"state":"confirmed","declared":true,"models":["claude-sonnet-5-5"]}`),
			Accounts:     []domain.InstallationAccount{{ToolAccountID: 7, Provider: "anthropic", Models: []byte(`["claude-sonnet-5-5"]`)}},
		},
		{
			ID: 2, MachineID: 10, Tool: "gemini",
			Capabilities: []byte(`{"state":"confirmed","declared":true,"models":["gemini-4-neon-medium"]}`),
			Accounts:     []domain.InstallationAccount{{ToolAccountID: 8, Provider: "google", Models: []byte(`["gemini-4-neon-medium"]`)}},
		},
	}
	accounts := []domain.ToolAccount{
		{ID: 7, OwnerUserID: 7, Provider: "anthropic", Label: "Claude", Type: domain.AccountTypeSubscription, BillingTier: domain.BillingTierPaid, PromptCacheTTL: domain.CacheWriteTTL1h},
		{ID: 8, OwnerUserID: 7, Provider: "google", Label: "Gemini", Type: domain.AccountTypeSubscription, BillingTier: domain.BillingTierFree},
	}
	originThreadID := int64(101)
	action := domain.Action{
		ID:             50,
		Type:           domain.ActionTypeSessionSpawn,
		State:          domain.ActionStateRequested,
		Depth:          1,
		OriginThreadID: &originThreadID,
		Parameters:     []byte(`{"machine_id":10,"machine":"workstation","tool":"claude-code","model":"claude-sonnet-5-5","tool_account_id":7,"level":"standard","rank":20,"role":"Builder","thread_id":101,"origin_thread_id":101,"choice":"odea","prompt_cache_ttl":"1h","prompt_cache_origin":"subscription"}`),
	}
	svc, repo := newAutoLaunchFallbackEnv(t, 7, installations, accounts, action)
	machineActor := domain.Actor{Kind: domain.ActorMachine, UserID: 7, MachineID: 10, MachineName: "workstation"}

	if _, err := svc.ReportActionResult(ctx, machineActor, 50, ActionResultInput{
		State:      domain.ActionStateRejected,
		ReasonCode: "repository_needs_approval",
		Detail:     "Project needs approval on claude-code.",
	}); err != nil {
		t.Fatalf("ReportActionResult: %v", err)
	}
	if len(repo.createdActions) != 1 {
		t.Fatalf("created actions = %d, want 1 retry action", len(repo.createdActions))
	}
	retryParams, _ := apiv3.DecodeActionParameters[apiv3.SpawnParameters](repo.createdActions[0].Parameters)
	if retryParams.Tool != "gemini" {
		t.Fatalf("retry tool = %q, want gemini", retryParams.Tool)
	}
	if !slices.Equal(retryParams.TriedTools, []string{"claude-code"}) {
		t.Fatalf("retry tried_tools = %v, want [claude-code]", retryParams.TriedTools)
	}
	if retryParams.PromptCacheTTL != "" || retryParams.PromptCacheOrigin != "" {
		t.Fatalf("retry prompt cache = (%q, %q), want cleared for gemini", retryParams.PromptCacheTTL, retryParams.PromptCacheOrigin)
	}
	if len(repo.refusals) != 0 {
		t.Fatalf("recorded %d refusals while retry succeeded, want 0", len(repo.refusals))
	}
}

func TestReportActionResultAutoLaunchExhaustionRecordsRefusalForRealOwnerWhenReportedByAdmin(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	installations := []domain.Installation{
		{
			ID: 1, MachineID: 10, Tool: "claude-code",
			Capabilities: []byte(`{"state":"confirmed","declared":true,"models":["claude-sonnet-5-5"]}`),
			Accounts:     []domain.InstallationAccount{{ToolAccountID: 7, Provider: "anthropic", Models: []byte(`["claude-sonnet-5-5"]`)}},
		},
	}
	accounts := []domain.ToolAccount{
		{ID: 7, OwnerUserID: 7, Provider: "anthropic", Label: "Claude", Type: domain.AccountTypeSubscription, BillingTier: domain.BillingTierPaid},
	}
	originThreadID := int64(101)
	action := domain.Action{
		ID:             51,
		Type:           domain.ActionTypeSessionSpawn,
		State:          domain.ActionStateRequested,
		Depth:          1,
		OriginThreadID: &originThreadID,
		Parameters:     []byte(`{"machine_id":10,"machine":"workstation","tool":"claude-code","model":"claude-sonnet-5-5","tool_account_id":7,"level":"standard","rank":20,"role":"Builder","repo":"demo-app","thread_id":101,"origin_thread_id":101,"choice":"odea"}`),
	}
	svc, repo := newAutoLaunchFallbackEnv(t, 7, installations, accounts, action)
	adminActor := domain.Actor{Kind: domain.ActorOperator, UserID: 99, UserLogin: "admin", PlatformAdmin: true}

	if _, err := svc.ReportActionResult(ctx, adminActor, 51, ActionResultInput{
		State:      domain.ActionStateRejected,
		ReasonCode: "repository_needs_approval",
		Detail:     "Project needs approval.",
	}); err != nil {
		t.Fatalf("ReportActionResult: %v", err)
	}
	if len(repo.createdActions) != 0 {
		t.Fatalf("created %d retry actions when exhausted, want 0", len(repo.createdActions))
	}
	if len(repo.refusals) != 1 {
		t.Fatalf("recorded %d launch refusals, want 1", len(repo.refusals))
	}
	recorded := repo.refusals[0]
	if recorded.OwnerUserID != 7 {
		t.Fatalf("refusal owner_user_id = %d, want real machine owner 7 (not admin 99)", recorded.OwnerUserID)
	}
	if recorded.Kind != domain.LaunchRefusalKindAutoLaunch || recorded.MachineID != 10 || recorded.Repo != "demo-app" {
		t.Fatalf("unexpected refusal metadata: %+v", recorded)
	}
	if !slices.Equal(recorded.TriedTools, []string{"claude-code"}) {
		t.Fatalf("refusal tried_tools = %v, want [claude-code]", recorded.TriedTools)
	}
}

func TestReportActionResultAutoLaunchNeverRetriesExplicitTool(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	installations := []domain.Installation{
		{
			ID: 1, MachineID: 10, Tool: "claude-code",
			Capabilities: []byte(`{"state":"confirmed","declared":true,"models":["claude-sonnet-5-5"]}`),
			Accounts:     []domain.InstallationAccount{{ToolAccountID: 7, Provider: "anthropic", Models: []byte(`["claude-sonnet-5-5"]`)}},
		},
		{
			ID: 2, MachineID: 10, Tool: "gemini",
			Capabilities: []byte(`{"state":"confirmed","declared":true,"models":["gemini-4-neon-medium"]}`),
			Accounts:     []domain.InstallationAccount{{ToolAccountID: 8, Provider: "google", Models: []byte(`["gemini-4-neon-medium"]`)}},
		},
	}
	accounts := []domain.ToolAccount{
		{ID: 7, OwnerUserID: 7, Provider: "anthropic", Type: domain.AccountTypeSubscription, BillingTier: domain.BillingTierPaid},
		{ID: 8, OwnerUserID: 7, Provider: "google", Type: domain.AccountTypeSubscription, BillingTier: domain.BillingTierFree},
	}
	action := domain.Action{
		ID:         52,
		Type:       domain.ActionTypeSessionSpawn,
		State:      domain.ActionStateRequested,
		Depth:      1,
		Parameters: []byte(`{"machine_id":10,"machine":"workstation","tool":"claude-code","model":"claude-sonnet-5-5","tool_account_id":7,"level":"standard","rank":20,"role":"Builder","choice":"requester"}`),
	}
	svc, repo := newAutoLaunchFallbackEnv(t, 7, installations, accounts, action)
	machineActor := domain.Actor{Kind: domain.ActorMachine, UserID: 7, MachineID: 10, MachineName: "workstation"}

	if _, err := svc.ReportActionResult(ctx, machineActor, 52, ActionResultInput{
		State:      domain.ActionStateRejected,
		ReasonCode: "repository_needs_approval",
		Detail:     "Explicit tool rejected.",
	}); err != nil {
		t.Fatalf("ReportActionResult: %v", err)
	}
	if len(repo.createdActions) != 0 {
		t.Fatalf("explicit tool must not trigger fallback retry, got %d actions", len(repo.createdActions))
	}
	if len(repo.refusals) != 0 {
		t.Fatalf("explicit tool rejection must not record auto_launch refusal, got %d", len(repo.refusals))
	}
}

func TestReportActionResultAutoLaunchRejectsIncompatibleIsolationAndSessionPromptCache(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	cases := []struct {
		name   string
		params string
	}{
		{
			name:   "worktree isolation unsupported by gemini",
			params: `{"machine_id":10,"machine":"workstation","tool":"claude-code","model":"claude-sonnet-5-5","tool_account_id":7,"level":"standard","rank":20,"role":"Builder","choice":"odea","isolation":"worktree"}`,
		},
		{
			name:   "explicit session prompt cache unsupported by gemini",
			params: `{"machine_id":10,"machine":"workstation","tool":"claude-code","model":"claude-sonnet-5-5","tool_account_id":7,"level":"standard","rank":20,"role":"Builder","choice":"odea","prompt_cache_ttl":"1h","prompt_cache_origin":"session"}`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			installations := []domain.Installation{
				{
					ID: 1, MachineID: 10, Tool: "claude-code",
					Capabilities: []byte(`{"state":"confirmed","declared":true,"models":["claude-sonnet-5-5"]}`),
					Accounts:     []domain.InstallationAccount{{ToolAccountID: 7, Provider: "anthropic", Models: []byte(`["claude-sonnet-5-5"]`)}},
				},
				{
					ID: 2, MachineID: 10, Tool: "gemini",
					Capabilities: []byte(`{"state":"confirmed","declared":true,"models":["gemini-4-neon-medium"]}`),
					Accounts:     []domain.InstallationAccount{{ToolAccountID: 8, Provider: "google", Models: []byte(`["gemini-4-neon-medium"]`)}},
				},
			}
			accounts := []domain.ToolAccount{
				{ID: 7, OwnerUserID: 7, Provider: "anthropic", Type: domain.AccountTypeSubscription, BillingTier: domain.BillingTierPaid},
				{ID: 8, OwnerUserID: 7, Provider: "google", Type: domain.AccountTypeSubscription, BillingTier: domain.BillingTierFree},
			}
			action := domain.Action{
				ID:         53,
				Type:       domain.ActionTypeSessionSpawn,
				State:      domain.ActionStateRequested,
				Depth:      1,
				Parameters: []byte(tc.params),
			}
			svc, repo := newAutoLaunchFallbackEnv(t, 7, installations, accounts, action)
			machineActor := domain.Actor{Kind: domain.ActorMachine, UserID: 7, MachineID: 10, MachineName: "workstation"}

			if _, err := svc.ReportActionResult(ctx, machineActor, 53, ActionResultInput{
				State:      domain.ActionStateRejected,
				ReasonCode: "launch_refused",
				Detail:     "Refused on claude-code.",
			}); err != nil {
				t.Fatalf("ReportActionResult: %v", err)
			}
			if len(repo.createdActions) != 0 {
				t.Fatalf("incompatible fallback tool must not be launched, got %+v", repo.createdActions)
			}
			if len(repo.refusals) != 1 || repo.refusals[0].OwnerUserID != 7 {
				t.Fatalf("expected 1 auto_launch refusal for owner 7, got %+v", repo.refusals)
			}
		})
	}
}

func TestReportActionResultAutoLaunchChecksStarterCapability(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	t.Run("skips tool without starter mode and retries tool offering starter", func(t *testing.T) {
		t.Parallel()
		installations := []domain.Installation{
			{
				ID: 1, MachineID: 10, Tool: "claude-code",
				Capabilities: []byte(`{"state":"confirmed","declared":true,"models":["claude-sonnet-5-5"],"present":{"odea/host.session.spawn":{"modes":["starter"]}}}`),
				Accounts:     []domain.InstallationAccount{{ToolAccountID: 7, Provider: "anthropic", Models: []byte(`["claude-sonnet-5-5"]`)}},
			},
			{
				ID: 2, MachineID: 10, Tool: "gemini",
				Capabilities: []byte(`{"state":"confirmed","declared":true,"models":["gemini-4-neon-medium"],"present":{"odea/host.session.spawn":{"modes":["starter"]}}}`),
				Accounts:     []domain.InstallationAccount{{ToolAccountID: 8, Provider: "google", Models: []byte(`["gemini-4-neon-medium"]`)}},
			},
			{
				ID: 3, MachineID: 10, Tool: "codex",
				Capabilities: []byte(`{"state":"confirmed","declared":true,"models":["gpt-6.1-terra"]}`),
				Accounts:     []domain.InstallationAccount{{ToolAccountID: 9, Provider: "openai", Models: []byte(`["gpt-6.1-terra"]`)}},
			},
		}
		accounts := []domain.ToolAccount{
			{ID: 7, OwnerUserID: 7, Provider: "anthropic", Type: domain.AccountTypeSubscription, BillingTier: domain.BillingTierPaid},
			{ID: 8, OwnerUserID: 7, Provider: "google", Type: domain.AccountTypeSubscription, BillingTier: domain.BillingTierFree},
			{ID: 9, OwnerUserID: 7, Provider: "openai", Type: domain.AccountTypeSubscription, BillingTier: domain.BillingTierPaid},
		}
		action := domain.Action{
			ID:         54,
			Type:       domain.ActionTypeSessionSpawn,
			State:      domain.ActionStateRequested,
			Depth:      1,
			Parameters: []byte(`{"machine_id":10,"machine":"workstation","tool":"claude-code","model":"claude-sonnet-5-5","tool_account_id":7,"level":"standard","rank":20,"role":"Builder","choice":"odea","starter":true}`),
		}
		svc, repo := newAutoLaunchFallbackEnv(t, 7, installations, accounts, action)
		adminActor := domain.Actor{Kind: domain.ActorOperator, UserID: 99, UserLogin: "admin", PlatformAdmin: true}

		if _, err := svc.ReportActionResult(ctx, adminActor, 54, ActionResultInput{
			State:      domain.ActionStateRejected,
			ReasonCode: "launch_refused",
			Detail:     "Refused on claude-code.",
		}); err != nil {
			t.Fatalf("ReportActionResult: %v", err)
		}
		if len(repo.createdActions) != 1 {
			t.Fatalf("created actions = %d, want 1 retry on gemini", len(repo.createdActions))
		}
		var retryParams apiv3.SpawnParameters
		if err := json.Unmarshal(repo.createdActions[0].Parameters, &retryParams); err != nil {
			t.Fatalf("unmarshal retry params: %v", err)
		}
		if retryParams.Tool != "gemini" || !retryParams.Starter {
			t.Fatalf("retry = (tool=%q, starter=%v), want (gemini, true)", retryParams.Tool, retryParams.Starter)
		}
		if !slices.Equal(retryParams.TriedTools, []string{"claude-code", "codex"}) {
			t.Fatalf("retry tried_tools = %v, want [claude-code codex]", retryParams.TriedTools)
		}
	})

	t.Run("stops and records refusal when no remaining tool offers starter", func(t *testing.T) {
		t.Parallel()
		installations := []domain.Installation{
			{
				ID: 1, MachineID: 10, Tool: "claude-code",
				Capabilities: []byte(`{"state":"confirmed","declared":true,"models":["claude-sonnet-5-5"],"present":{"odea/host.session.spawn":{"modes":["starter"]}}}`),
				Accounts:     []domain.InstallationAccount{{ToolAccountID: 7, Provider: "anthropic", Models: []byte(`["claude-sonnet-5-5"]`)}},
			},
			{
				ID: 2, MachineID: 10, Tool: "gemini",
				Capabilities: []byte(`{"state":"confirmed","declared":true,"models":["gemini-4-neon-medium"]}`),
				Accounts:     []domain.InstallationAccount{{ToolAccountID: 8, Provider: "google", Models: []byte(`["gemini-4-neon-medium"]`)}},
			},
		}
		accounts := []domain.ToolAccount{
			{ID: 7, OwnerUserID: 7, Provider: "anthropic", Type: domain.AccountTypeSubscription, BillingTier: domain.BillingTierPaid},
			{ID: 8, OwnerUserID: 7, Provider: "google", Type: domain.AccountTypeSubscription, BillingTier: domain.BillingTierFree},
		}
		action := domain.Action{
			ID:         55,
			Type:       domain.ActionTypeSessionSpawn,
			State:      domain.ActionStateRequested,
			Depth:      1,
			Parameters: []byte(`{"machine_id":10,"machine":"workstation","tool":"claude-code","model":"claude-sonnet-5-5","tool_account_id":7,"level":"standard","rank":20,"role":"Builder","choice":"odea","starter":true}`),
		}
		svc, repo := newAutoLaunchFallbackEnv(t, 7, installations, accounts, action)
		machineActor := domain.Actor{Kind: domain.ActorMachine, UserID: 7, MachineID: 10, MachineName: "workstation"}

		if _, err := svc.ReportActionResult(ctx, machineActor, 55, ActionResultInput{
			State:      domain.ActionStateRejected,
			ReasonCode: "launch_refused",
			Detail:     "Refused on claude-code.",
		}); err != nil {
			t.Fatalf("ReportActionResult: %v", err)
		}
		if len(repo.createdActions) != 0 {
			t.Fatalf("must not launch tool without starter capability, got %+v", repo.createdActions)
		}
		if len(repo.refusals) != 1 || !slices.Equal(repo.refusals[0].TriedTools, []string{"claude-code", "gemini"}) {
			t.Fatalf("expected 1 refusal with tried_tools=[claude-code gemini], got %+v", repo.refusals)
		}
	})
}

func TestReportActionResultAutoLaunchFallbackUpdatesToolVersionMajor(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	cases := []struct {
		name           string
		fallbackMajor  string
		wantRetryMajor string
	}{
		{name: "replaces refused major with fallback active major", fallbackMajor: "1", wantRetryMajor: "1"},
		{name: "clears refused major when fallback has no major", fallbackMajor: "", wantRetryMajor: ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			installations := []domain.Installation{
				{
					ID: 1, MachineID: 10, Tool: "claude-code", VersionMajor: "2",
					Capabilities: []byte(`{"state":"confirmed","declared":true,"models":["claude-sonnet-5-5"]}`),
					Accounts:     []domain.InstallationAccount{{ToolAccountID: 7, Provider: "anthropic", Models: []byte(`["claude-sonnet-5-5"]`)}},
				},
				{
					ID: 2, MachineID: 10, Tool: "gemini", VersionMajor: tc.fallbackMajor,
					Capabilities: []byte(`{"state":"confirmed","declared":true,"models":["gemini-4-neon-medium"]}`),
					Accounts:     []domain.InstallationAccount{{ToolAccountID: 8, Provider: "google", Models: []byte(`["gemini-4-neon-medium"]`)}},
				},
			}
			accounts := []domain.ToolAccount{
				{ID: 7, OwnerUserID: 7, Provider: "anthropic", Label: "Claude", Type: domain.AccountTypeSubscription, BillingTier: domain.BillingTierPaid},
				{ID: 8, OwnerUserID: 7, Provider: "google", Label: "Gemini", Type: domain.AccountTypeSubscription, BillingTier: domain.BillingTierFree},
			}
			originThreadID := int64(101)
			action := domain.Action{
				ID:             56,
				Type:           domain.ActionTypeSessionSpawn,
				State:          domain.ActionStateRequested,
				Depth:          1,
				OriginThreadID: &originThreadID,
				Parameters:     []byte(`{"machine_id":10,"machine":"workstation","tool":"claude-code","tool_version_major":"2","model":"claude-sonnet-5-5","tool_account_id":7,"level":"standard","rank":20,"role":"Builder","thread_id":101,"origin_thread_id":101,"choice":"odea"}`),
			}
			svc, repo := newAutoLaunchFallbackEnv(t, 7, installations, accounts, action)
			machineActor := domain.Actor{Kind: domain.ActorMachine, UserID: 7, MachineID: 10, MachineName: "workstation"}

			if _, err := svc.ReportActionResult(ctx, machineActor, 56, ActionResultInput{
				State:      domain.ActionStateRejected,
				ReasonCode: "repository_needs_approval",
				Detail:     "Project needs approval on claude-code.",
			}); err != nil {
				t.Fatalf("ReportActionResult: %v", err)
			}
			if len(repo.createdActions) != 1 {
				t.Fatalf("created actions = %d, want 1 retry action", len(repo.createdActions))
			}
			retryParams, _ := apiv3.DecodeActionParameters[apiv3.SpawnParameters](repo.createdActions[0].Parameters)
			if retryParams.Tool != "gemini" {
				t.Fatalf("retry tool = %q, want gemini", retryParams.Tool)
			}
			if retryParams.ToolVersionMajor != tc.wantRetryMajor {
				t.Fatalf("retry tool_version_major = %q, want %q", retryParams.ToolVersionMajor, tc.wantRetryMajor)
			}
		})
	}
}
