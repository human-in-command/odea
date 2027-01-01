package launch

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"odea/server/internal/app/shared"
	"odea/server/internal/app/toolaccounts"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type apiDeclTestRepo struct {
	*lot1aOrchRepo
	upserted map[string]domain.ToolAccount
}

func (r *apiDeclTestRepo) UpsertInventoryChoice(_ context.Context, c domain.InventoryChoice) (domain.InventoryChoice, error) {
	return c, nil
}

func (r *apiDeclTestRepo) UpsertToolAccount(_ context.Context, acc domain.ToolAccount) (domain.ToolAccount, error) {
	if r.upserted == nil {
		r.upserted = make(map[string]domain.ToolAccount)
	}
	if prev, ok := r.upserted[acc.Key]; ok {
		acc.ID = prev.ID
	} else {
		acc.ID = int64(len(r.upserted) + 1)
	}
	r.upserted[acc.Key] = acc
	return acc, nil
}

func TestPutConnectorToolAccounts_APIAccountDeclarationAndHygiene(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)
	orchRepo := &apiDeclTestRepo{lot1aOrchRepo: &lot1aOrchRepo{}}
	bus := &recordingEventBus{}
	var logBuf bytes.Buffer
	accountStores := lot1aAccountStores(orchRepo.lot1aOrchRepo)
	accountStores.ToolAccounts, accountStores.ConnectorConfig = orchRepo, orchRepo
	accountStores.AccountMerge = noAccountMerge{}
	svc := newTestService(stubTxManager{}, lot1aStores(orchRepo.lot1aOrchRepo), accountStores, &lot1aMachineRepo{}, &lot1aSessionRepo{}, nil, bus, &stubClock{now: now})
	svc.stores.ToolAccounts = orchRepo
	svc.stores.ConnectorConfig = orchRepo
	svc.SetLogger(slog.New(slog.NewTextHandler(&logBuf, nil)))
	svc.accounts.SetLogger(slog.New(slog.NewTextHandler(&logBuf, nil)))

	machineActor := domain.Actor{Kind: domain.ActorMachine, UserID: 1, MachineID: 10, MachineName: "nomade"}

	rawSecret := "AIza" + "SyDummySecretValueForHygieneCheck123"
	_, err := svc.accounts.PutConnectorToolAccounts(ctx, machineActor, []toolaccounts.ConnectorToolAccountInput{
		{
			Provider:   "google",
			Label:      "Google API",
			Type:       domain.AccountTypeAPI,
			Identifier: rawSecret,
		},
	})
	assertRefusal(t, err, http.StatusUnprocessableEntity, apiv3.CodeInvalidField)
	if len(orchRepo.toolAccounts) != 0 {
		t.Fatalf("expected 0 tool accounts after raw key rejection, got %d", len(orchRepo.toolAccounts))
	}
	if strings.Contains(logBuf.String(), rawSecret) {
		t.Fatalf("raw API key leaked into logs: %s", logBuf.String())
	}

	res, err := svc.accounts.PutConnectorToolAccounts(ctx, machineActor, []toolaccounts.ConnectorToolAccountInput{
		{
			Provider:   "google",
			Label:      "Google API #1",
			Type:       domain.AccountTypeAPI,
			Identifier: "google:api:fp-111111",
			State:      "confirmed",
		},
		{
			Provider:   "google",
			Label:      "Google API #2",
			Type:       domain.AccountTypeAPI,
			Identifier: "google:api:fp-222222",
			State:      "confirmed",
		},
	})
	if err != nil {
		t.Fatalf("PutConnectorToolAccounts: %v", err)
	}
	if len(res) != 2 {
		t.Fatalf("got %d results, want 2", len(res))
	}
	if len(orchRepo.upserted) != 2 {
		t.Fatalf("got %d stored accounts, want 2", len(orchRepo.upserted))
	}
	for _, acc := range orchRepo.upserted {
		if acc.Type != domain.AccountTypeAPI {
			t.Fatalf("account %q type = %q, want %q", acc.Key, acc.Type, domain.AccountTypeAPI)
		}
	}
	for _, ev := range bus.events {
		if bytes.Contains(ev.Payload, []byte(rawSecret)) {
			t.Fatalf("raw API key leaked into bus event: %s", string(ev.Payload))
		}
	}
}

func TestLaunchSession_ExplicitAPIAccountOnlyAndNoFallback(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)
	apiAccID := int64(101)
	subAccID := int64(102)
	anthID := int64(103)

	newEnv := func(apiAccount domain.ToolAccount, withSub bool) (*Service, *lot1aOrchRepo, *recordingEventBus) {
		accounts := []domain.ToolAccount{apiAccount}
		instAccounts := []domain.InstallationAccount{
			{InstallationID: 1, ToolAccountID: apiAccID, Provider: "google", Models: json.RawMessage(`["gemini-2.5-pro"]`)},
		}
		if withSub {
			accounts = append(accounts,
				domain.ToolAccount{ID: subAccID, OwnerUserID: 1, Provider: "google", Label: "Google Plan", Type: domain.AccountTypeSubscription, BillingTier: domain.BillingTierPaid, Key: "google:plan"},
				domain.ToolAccount{ID: anthID, OwnerUserID: 1, Provider: "anthropic", Label: "Claude Plan", Type: domain.AccountTypeSubscription, BillingTier: domain.BillingTierPaid, Key: "anthropic:plan"},
			)
			instAccounts = append(instAccounts,
				domain.InstallationAccount{InstallationID: 1, ToolAccountID: subAccID, Provider: "google", Models: json.RawMessage(`["gemini-2.5-pro"]`)},
			)
		}
		orchRepo := &lot1aOrchRepo{
			installations: []domain.Installation{
				{
					ID:           1,
					MachineID:    10,
					MachineName:  "nomade",
					Tool:         "pi",
					Capabilities: []byte(`{"parallel_accounts":"yes","models":["gemini-2.5-pro"]}`),
					Accounts:     instAccounts,
				},
			},
			toolAccounts: accounts,
		}
		machines := &lot1aMachineRepo{machines: map[string]domain.Machine{
			"nomade": {ID: 10, OwnerUserID: 1, Name: "nomade"},
		}}
		bus := &recordingEventBus{}
		svc := newTestService(stubTxManager{}, lot1aStores(orchRepo), lot1aAccountStores(orchRepo), machines, &lot1aSessionRepo{}, nil, bus, &stubClock{now: now})
		return svc, orchRepo, bus
	}

	operator := domain.Actor{Kind: domain.ActorOperator, UserID: 1, UserLogin: "owner"}
	healthyAPI := domain.ToolAccount{
		ID:          apiAccID,
		OwnerUserID: 1,
		Provider:    "google",
		Label:       "Google API #1",
		Type:        domain.AccountTypeAPI,
		BillingTier: domain.BillingTierFree,
		ManualOnly:  true,
		Key:         "google:api:fp-111111",
	}

	// A launch with no tool_account_id never picks a Manual API account, even alone.
	svcAlone, _, _ := newEnv(healthyAPI, false)
	_, err := svcAlone.LaunchSession(ctx, operator, LaunchSessionInput{
		Machine: "nomade", Tool: "pi", Model: "gemini-2.5-pro", Role: "Worker",
	})
	assertRefusal(t, err, http.StatusConflict, apiv3.CodeExplicitAccountRequired)

	_, err = svcAlone.LaunchSession(ctx, operator, LaunchSessionInput{
		Machine: "nomade", Level: "standard", Role: "Worker",
	})
	if err == nil {
		t.Fatal("a level launch must not pick a Manual API account")
	}
	autoAPI := healthyAPI
	autoAPI.ManualOnly = false
	svcAuto, repoAuto, _ := newEnv(autoAPI, false)
	repoAuto.installations[0].Tool = "gemini"
	repoAuto.installations[0].Capabilities = []byte(`{"models":["gemini-4-hydrogen-medium"]}`)
	repoAuto.installations[0].Accounts[0].Models = json.RawMessage(`["gemini-4-hydrogen-medium"]`)
	picked, err := svcAuto.LaunchSession(ctx, operator, LaunchSessionInput{
		Machine: "nomade", Level: "standard", Role: "Worker",
	})
	if err != nil {
		t.Fatalf("level LaunchSession with an API account in Auto: %v", err)
	}
	var pickedParams apiv3.SpawnParameters
	if err := json.Unmarshal(picked.Action.Parameters, &pickedParams); err != nil {
		t.Fatalf("unmarshal spawn parameters: %v", err)
	}
	if pickedParams.ToolAccountID != apiAccID || pickedParams.Tool != "gemini" || pickedParams.Provider != "google" || pickedParams.AccountKey != "google:api:fp-111111" ||
		pickedParams.AccountType != domain.AccountTypeAPI || pickedParams.Model == nil || *pickedParams.Model != "gemini-4-hydrogen-medium" {
		t.Fatalf("unexpected spawn parameters for an API account in Auto: %+v", pickedParams)
	}

	svcBoth, _, _ := newEnv(healthyAPI, true)
	res, err := svcBoth.LaunchSession(ctx, operator, LaunchSessionInput{
		Machine: "nomade", Tool: "pi", Model: "gemini-2.5-pro", ToolAccountID: &apiAccID, Role: "Worker",
	})
	if err != nil {
		t.Fatalf("explicit LaunchSession failed: %v", err)
	}
	if res.Action.TargetToolAccountID == nil || *res.Action.TargetToolAccountID != apiAccID {
		t.Fatalf("TargetToolAccountID = %v, want %d", res.Action.TargetToolAccountID, apiAccID)
	}
	var spawnParams apiv3.SpawnParameters
	if err := json.Unmarshal(res.Action.Parameters, &spawnParams); err != nil {
		t.Fatalf("unmarshal spawn parameters: %v", err)
	}
	if spawnParams.ToolAccountID != apiAccID || spawnParams.AccountKey != "google:api:fp-111111" || spawnParams.AccountType != domain.AccountTypeAPI {
		t.Fatalf("unexpected spawn account params: %+v", spawnParams)
	}

	for _, model := range []string{"", "default"} {
		svcNoModel, repoNoModel, _ := newEnv(healthyAPI, true)
		_, err = svcNoModel.LaunchSession(ctx, operator, LaunchSessionInput{
			Machine: "nomade", Tool: "pi", Level: "basic", Model: model, ToolAccountID: &apiAccID, Role: "Worker",
		})
		assertRefusal(t, err, http.StatusConflict, apiv3.CodeExplicitAccountModelRequired)
		var ref *domain.Refusal
		if !errors.As(err, &ref) || !strings.Contains(ref.WhatToDo, "--model <id>") || !strings.Contains(ref.WhatToDo, "gemini-2.5-pro") {
			t.Fatalf("what_to_do does not name --model and the declared model: %+v", ref)
		}
		if len(repoNoModel.createdActions) != 0 {
			t.Fatalf("model %q: %d launch actions created, want none", model, len(repoNoModel.createdActions))
		}
	}

	missingID := int64(9999)
	_, err = svcBoth.LaunchSession(ctx, operator, LaunchSessionInput{
		Machine: "nomade", Tool: "pi", Model: "gemini-2.5-pro", ToolAccountID: &missingID, Role: "Worker",
	})
	assertRefusal(t, err, http.StatusNotFound, apiv3.CodeUnknownAccount)

	suspAPI := healthyAPI
	suspAPI.Suspended = true
	svcSusp, _, _ := newEnv(suspAPI, true)
	_, err = svcSusp.LaunchSession(ctx, operator, LaunchSessionInput{
		Machine: "nomade", Tool: "pi", Model: "gemini-2.5-pro", ToolAccountID: &apiAccID, Role: "Worker",
	})
	assertRefusal(t, err, http.StatusConflict, domain.CodeAccountSuspended)

	authFailAPI := healthyAPI
	authFailAPI.Capabilities = []byte(`{"machines":{"nomade":{"key":"google:api:fp-111111","state":"confirmed","error":"missing key file","error_code":"auth_failed"}}}`)
	svcAuthFail, _, _ := newEnv(authFailAPI, true)
	_, err = svcAuthFail.LaunchSession(ctx, operator, LaunchSessionInput{
		Machine: "nomade", Tool: "pi", Model: "gemini-2.5-pro", ToolAccountID: &apiAccID, Role: "Worker",
	})
	assertRefusal(t, err, http.StatusConflict, apiv3.CodeAccountCredentialUnavailable)

	rateLimAPI := healthyAPI
	rateLimAPI.Capabilities = []byte(`{"machines":{"nomade":{"key":"google:api:fp-111111","state":"confirmed","error":"429","error_code":"rate_limited"}}}`)
	svcRateLim, _, _ := newEnv(rateLimAPI, true)
	_, err = svcRateLim.LaunchSession(ctx, operator, LaunchSessionInput{
		Machine: "nomade", Tool: "pi", Model: "gemini-2.5-pro", ToolAccountID: &apiAccID, Role: "Worker",
	})
	assertRefusal(t, err, http.StatusConflict, apiv3.CodeAccountExhausted)
}

type spentKeyUsage struct {
	sessions []domain.UsageScreenSessionInput
}

func (u spentKeyUsage) ListOwnerKeyUsage(context.Context, int64, []int64, time.Time, time.Time) ([]domain.UsageScreenSessionInput, map[int64]bool, error) {
	return u.sessions, nil, nil
}

func TestANamedKeyEstimatedFullStillLaunches(t *testing.T) {
	now := time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)
	keyID, model, paid := int64(101), "claude-sonnet-5-5", apiv3.BillingTierPaid
	key := domain.ToolAccount{
		ID: keyID, OwnerUserID: 1, Provider: "anthropic", Label: "Work key", Key: "anthropic:api:0011",
		Type: domain.AccountTypeAPI, BillingTier: paid,
		UnusedCredit: apiv3.UnusedCreditLost, CreditPerMonthUSD: 1, CreditRenewsOn: "2027-01-01",
	}
	repo := &lot1aOrchRepo{
		toolAccounts: []domain.ToolAccount{key},
		installations: []domain.Installation{{
			ID: 1, MachineID: 10, MachineName: "nomade", Tool: "pi",
			Capabilities: []byte(`{"parallel_accounts":"yes","models":["claude-sonnet-5-5"]}`),
			Accounts: []domain.InstallationAccount{
				{InstallationID: 1, ToolAccountID: keyID, Provider: "anthropic", Models: json.RawMessage(`["claude-sonnet-5-5"]`)},
			},
		}},
	}
	machines := &lot1aMachineRepo{machines: map[string]domain.Machine{"nomade": {ID: 10, OwnerUserID: 1, Name: "nomade"}}}
	svc := newTestService(stubTxManager{}, lot1aStores(repo), lot1aAccountStores(repo), machines, &lot1aSessionRepo{}, nil, &recordingEventBus{}, &stubClock{now: now})
	usage := spentKeyUsage{sessions: []domain.UsageScreenSessionInput{{
		ToolAccountID: &keyID, Tool: "pi", Provider: "anthropic", Model: &model, BillingTier: &paid,
		CostMinutes: []domain.UsageCostMinute{{Minute: now.Add(-time.Hour), Output: 10_000_000}},
	}}}
	svc.stores.KeyCredit = &shared.KeyCredit{Usage: usage}
	windows := svc.stores.KeyCredit.With(context.Background(), 1, repo.toolAccounts, nil, now)
	if len(windows) != 1 || *windows[0].Utilization < 100 {
		t.Fatalf("estimate = %+v, want a full key", windows)
	}

	launched, err := svc.LaunchSession(context.Background(), domain.Actor{Kind: domain.ActorOperator, UserID: 1, UserLogin: "owner"},
		LaunchSessionInput{Machine: "nomade", Tool: "pi", Model: model, Role: "Worker", ToolAccountID: &keyID})
	if err != nil {
		t.Fatal(err)
	}
	var params apiv3.SpawnParameters
	if err := json.Unmarshal(launched.Action.Parameters, &params); err != nil || params.ToolAccountID != keyID {
		t.Fatalf("spawn parameters = %+v, %v", params, err)
	}
}

func TestAKeyMeasuredFullIsNotPickedOnAnEmptyEstimate(t *testing.T) {
	now := time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)
	keyID, planID := int64(101), int64(102)
	half, full, resets := 50.0, 100.0, now.Add(time.Hour)
	repo := &lot1aOrchRepo{
		toolAccounts: []domain.ToolAccount{
			{
				ID: keyID, OwnerUserID: 1, Provider: "anthropic", Label: "Work key", Key: "anthropic:api:0011",
				Type: domain.AccountTypeAPI, BillingTier: domain.BillingTierPaid,
				UnusedCredit: apiv3.UnusedCreditLost, CreditPerMonthUSD: 100, CreditRenewsOn: "2027-01-01",
			},
			{ID: planID, OwnerUserID: 1, Provider: "anthropic", Label: "Plan", Key: "anthropic:plan", Type: domain.AccountTypeSubscription, BillingTier: domain.BillingTierPaid},
		},
		installations: []domain.Installation{{
			ID: 1, MachineID: 10, MachineName: "nomade", Tool: "pi",
			Capabilities: []byte(`{"parallel_accounts":"yes","models":["claude-sonnet-5-5"]}`),
			Accounts: []domain.InstallationAccount{
				{InstallationID: 1, ToolAccountID: keyID, Provider: "anthropic", Models: json.RawMessage(`["claude-sonnet-5-5"]`)},
				{InstallationID: 1, ToolAccountID: planID, Provider: "anthropic", Models: json.RawMessage(`["claude-sonnet-5-5"]`)},
			},
		}},
		quotas: []domain.QuotaWindow{{ToolAccountID: planID, WindowName: "5h", Utilization: &half, MeasuredAt: now, ResetsAt: &resets}},
	}
	machines := &lot1aMachineRepo{machines: map[string]domain.Machine{"nomade": {ID: 10, OwnerUserID: 1, Name: "nomade"}}}
	svc := newTestService(stubTxManager{}, lot1aStores(repo), lot1aAccountStores(repo), machines, &lot1aSessionRepo{}, nil, &recordingEventBus{}, &stubClock{now: now})
	svc.stores.KeyCredit = &shared.KeyCredit{Usage: spentKeyUsage{}}
	picked := func() int64 {
		launched, err := svc.LaunchSession(context.Background(), domain.Actor{Kind: domain.ActorOperator, UserID: 1, UserLogin: "owner"},
			LaunchSessionInput{Machine: "nomade", Tool: "pi", Model: "claude-sonnet-5-5", Role: "Worker"})
		if err != nil {
			t.Fatal(err)
		}
		var params apiv3.SpawnParameters
		if err := json.Unmarshal(launched.Action.Parameters, &params); err != nil {
			t.Fatal(err)
		}
		return params.ToolAccountID
	}
	if got := picked(); got != keyID {
		t.Fatalf("with no measure the key goes first, got account %d", got)
	}
	repo.quotas = append(repo.quotas, domain.QuotaWindow{
		ToolAccountID: keyID, WindowName: "credit", Utilization: &full, Used: &full, Limit: &full, MeasuredAt: now,
	})
	if got := picked(); got != planID {
		t.Fatalf("a key measured full is picked: %d", got)
	}
}
