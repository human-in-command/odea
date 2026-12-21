package orchestration

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	orchestrationports "odea/server/internal/ports/orchestration"
	"odea/shared/apiv3"
)

type toolAccountsLightStubRepo struct {
	orchestrationports.ToolAccountRepository
	orchestrationports.QuotaArbitrationRepository
	orchestrationports.LevelOverrideRepository
	orchestrationports.OrchestrationLevelRepository
	data             orchestrationports.OwnerToolAccountData
	openSessions     []domain.ArbitrationSession
	autoSwitch       bool
	lastLaunches     []domain.ProviderLastLaunch
	overrides        []domain.UserLevelOverride
	choices          []domain.LevelModelChoice
	loadDataCalls    int
	openSessionCalls int
	modelSelectCalls int
}

func (r *toolAccountsLightStubRepo) LoadOwnerToolAccountData(_ context.Context, _ int64) (orchestrationports.OwnerToolAccountData, error) {
	r.loadDataCalls++
	return r.data, nil
}

func (r *toolAccountsLightStubRepo) LoadOwnerModelSelectionData(_ context.Context, _ int64) (orchestrationports.OwnerModelSelectionData, error) {
	r.modelSelectCalls++
	return orchestrationports.OwnerModelSelectionData{
		OwnerToolAccountData:    r.data,
		AutoSwitchOnUnavailable: r.autoSwitch,
		LevelOverrides:          r.overrides,
		LevelChoices:            r.choices,
		LastLaunches:            r.lastLaunches,
	}, nil
}

func (r *toolAccountsLightStubRepo) ListOpenSessionsForArbitration(_ context.Context, _ int64) ([]domain.ArbitrationSession, error) {
	r.openSessionCalls++
	return r.openSessions, nil
}

func TestListUIToolAccountsSkipsModelSelectionQueriesAndMatchesAccounts(t *testing.T) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	util := 42.5
	resetAt := now.Add(2 * time.Hour)
	lastMsgAt := now.Add(-1 * time.Minute)
	accID := int64(10)

	repo := &toolAccountsLightStubRepo{
		data: orchestrationports.OwnerToolAccountData{
			Accounts: []domain.ToolAccount{
				{
					ID:            accID,
					OwnerUserID:   7,
					Provider:      "anthropic",
					Label:         "Claude Primary",
					Type:          domain.AccountTypeSubscription,
					BillingTier:   domain.BillingTierPaid,
					PreferredTool: "claude-code",
					Key:           "anthropic:primary",
					Weight:        domain.WeightNormal,
					CreatedAt:     now.Add(-24 * time.Hour),
				},
			},
			Quotas: []domain.QuotaWindow{
				{
					ID:            1,
					ToolAccountID: accID,
					Scope:         "claude",
					WindowName:    "5h",
					Utilization:   &util,
					ResetsAt:      &resetAt,
					MeasuredAt:    now.Add(-5 * time.Minute),
					Source:        "connector",
					Reliability:   "official",
				},
			},
			Installations: []domain.Installation{
				{
					ID:            20,
					MachineID:     30,
					MachineName:   "devbox",
					Tool:          "claude-code",
					Version:       "1.0.0",
					ToolAccountID: &accID,
					Capabilities:  []byte(`{"models":[{"id":"claude-sonnet-4-5","rank":20,"default":true}]}`),
					CompatStatus:  domain.CompatStatusSupported,
				},
			},
		},
		openSessions: []domain.ArbitrationSession{
			{
				SessionID:        100,
				AgentType:        "claude-code",
				MachineID:        30,
				ToolAccountID:    &accID,
				StartedAt:        now.Add(-10 * time.Minute),
				LastOwnMessageAt: &lastMsgAt,
			},
		},
		autoSwitch: true,
		lastLaunches: []domain.ProviderLastLaunch{
			{Provider: "anthropic", At: now.Add(-30 * time.Minute)},
		},
		overrides: []domain.UserLevelOverride{
			{OwnerUserID: 7, Tool: "claude-code", Provider: "anthropic", ModelID: "claude-sonnet-4-5", Rank: 20},
		},
		choices: []domain.LevelModelChoice{
			{Tool: "claude-code", Provider: "anthropic", LevelRank: 20, ModelID: "claude-sonnet-4-5"},
		},
	}

	svc := NewService(nil, Stores{
		ToolAccounts:   repo,
		Quotas:         repo,
		LevelOverrides: repo,
		Levels:         repo,
	}, nil, nil, nil, nil, ports.NewFakeClock(now))
	operator := domain.Actor{Kind: domain.ActorOperator, UserID: 7}

	lightAccounts, err := svc.ListUIToolAccounts(context.Background(), operator)
	if err != nil {
		t.Fatalf("ListUIToolAccounts: %v", err)
	}
	if repo.loadDataCalls != 1 || repo.openSessionCalls != 1 {
		t.Fatalf("unexpected light calls: loadData=%d openSessions=%d", repo.loadDataCalls, repo.openSessionCalls)
	}
	if repo.modelSelectCalls != 0 {
		t.Fatalf("ListUIToolAccounts must not read model-selection-only data, got %d reads", repo.modelSelectCalls)
	}

	msView, err := svc.GetUIModelSelection(context.Background(), operator)
	if err != nil {
		t.Fatalf("GetUIModelSelection: %v", err)
	}
	// The overview reads everything it needs from the owner in one repository call
	// (tool accounts, auto-switch flag, level overrides and choices, last launches).
	if repo.modelSelectCalls != 1 || repo.loadDataCalls != 1 {
		t.Fatalf("GetUIModelSelection reads: modelSelection=%d (want 1), toolAccounts=%d (want unchanged 1)", repo.modelSelectCalls, repo.loadDataCalls)
	}
	if !msView.AutoSwitchOnUnavailable || len(msView.Choices) != 1 {
		t.Fatalf("GetUIModelSelection dropped consolidated data: autoSwitch=%v choices=%+v", msView.AutoSwitchOnUnavailable, msView.Choices)
	}
	if !reflect.DeepEqual(lightAccounts, msView.Accounts) {
		t.Fatalf("ListUIToolAccounts differs from GetUIModelSelection.Accounts:\n light: %+v\n full:  %+v", lightAccounts, msView.Accounts)
	}
	if len(lightAccounts) != 1 || lightAccounts[0].IdleSessions != 1 {
		t.Fatalf("expected 1 account with 1 idle session, got %+v", lightAccounts)
	}

	// Non-operator/non-admin actors are rejected with ui_only forbidden.
	_, err = svc.ListUIToolAccounts(context.Background(), domain.Actor{Kind: domain.ActorSession, UserID: 7})
	var ref *domain.Refusal
	if !errors.As(err, &ref) || ref.Code != apiv3.CodeUIOnly {
		t.Fatalf("expected ui_only refusal for session actor, got %v", err)
	}
}
