package handoff

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"odea/server/internal/domain"
)

func TestWakeExplicitAPIAccountSetup_PreservesKeyAndNeverSwitches(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)
	apiAccID := int64(101)
	subAccID := int64(102)
	model := "gemini-2.5-pro"

	newSvc := func(apiAcc domain.ToolAccount) *Service {
		orchRepo := &lot1aOrchRepo{
			installations: []domain.Installation{
				{
					ID:           1,
					MachineID:    10,
					MachineName:  "nomade",
					Tool:         "pi",
					Capabilities: []byte(`{"parallel_accounts":"yes","models":["gemini-2.5-pro"]}`),
					Accounts: []domain.InstallationAccount{
						{InstallationID: 1, ToolAccountID: apiAccID, Provider: "google", Models: json.RawMessage(`["gemini-2.5-pro"]`)},
						{InstallationID: 1, ToolAccountID: subAccID, Provider: "google", Models: json.RawMessage(`["gemini-2.5-pro"]`)},
					},
				},
			},
			toolAccounts: []domain.ToolAccount{
				apiAcc,
				{ID: subAccID, OwnerUserID: 1, Provider: "google", Label: "Google Plan", Type: domain.AccountTypeSubscription, BillingTier: domain.BillingTierPaid, Key: "google:plan"},
			},
		}
		machines := &lot1aMachineRepo{machines: map[string]domain.Machine{
			"nomade": {ID: 10, OwnerUserID: 1, Name: "nomade"},
		}}
		return newTestService(stubTxManager{}, lot1aStores(orchRepo), machines, &lot1aSessionRepo{}, &recordingEventBus{}, &stubClock{now: now})
	}

	sess := domain.SessionDetail{
		Session: domain.Session{
			ID:            501,
			AgentID:       11,
			Code:          "cucgn",
			Adapter:       "pi",
			ToolAccountID: &apiAccID,
		},
		AgentName:   "dev",
		AgentType:   "pi",
		MachineID:   10,
		MachineName: "nomade",
		OwnerUserID: 1,
	}
	claimed := domain.Handoff{ID: 77, SessionID: 501}
	handoffParams := handoffParameters{Tool: "pi", Model: model, Level: "standard"}

	// A Manual API account wakes on the exact same API account (never switches to Google Plan).
	healthyAPI := domain.ToolAccount{
		ID: apiAccID, OwnerUserID: 1, Provider: "google", Label: "Google API #1",
		Type: domain.AccountTypeAPI, Key: "google:api:fp-111111", ManualOnly: true,
	}
	prep, err := newSvc(healthyAPI).wakeSetup(ctx, sess, claimed, handoffParams)
	if err != nil {
		t.Fatalf("wakeSetup failed: %v", err)
	}
	if prep.TargetAccountID == nil || *prep.TargetAccountID != apiAccID {
		t.Fatalf("wakeSetup TargetAccountID = %v, want %d", prep.TargetAccountID, apiAccID)
	}

	// Refused/missing API key on wake stays hibernated (ErrConflict) and never switches to Google Plan.
	authFailAPI := healthyAPI
	authFailAPI.Capabilities = []byte(`{"machines":{"nomade":{"key":"google:api:fp-111111","state":"confirmed","error":"missing key","error_code":"auth_failed"}}}`)
	_, err = newSvc(authFailAPI).wakeSetup(ctx, sess, claimed, handoffParams)
	if !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("expected ErrConflict when API key unavailable on wake, got %v", err)
	}

	unknownMajor := newSvc(healthyAPI)
	installations, _ := unknownMajor.stores.Installations.ListInstallationsByMachine(ctx, 10)
	installations[0].UntestedMajor = true
	if _, err = unknownMajor.wakeSetup(ctx, sess, claimed, handoffParams); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("a wake-up must not start an unconfirmed major, got %v", err)
	}

	autoAPI := healthyAPI
	autoAPI.ManualOnly = false
	if _, handled, err := newSvc(autoAPI).wakeExplicitAPIAccountSetup(ctx, sess, handoffParams); handled || err != nil {
		t.Fatalf("an API account in Auto wakes by arbitration: handled=%v err=%v", handled, err)
	}
}
