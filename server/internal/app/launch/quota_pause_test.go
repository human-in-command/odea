package launch

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"odea/server/internal/app/toolaccounts"
	"odea/server/internal/domain"
)

func TestFreeAccountPauseIsPerQuota(t *testing.T) {
	now := time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)
	accID := int64(42)
	repo := &freeBackoffStubRepo{accounts: []domain.ToolAccount{{
		ID: accID, OwnerUserID: 7, Provider: "google", BillingTier: domain.BillingTierFree, Key: "google:free",
	}}}
	svc := newTestService(nil, Stores{ToolAccounts: repo}, toolaccounts.Stores{ToolAccounts: repo}, nil, nil, nil, nil, nil)
	actor := domain.Actor{Kind: domain.ActorMachine, UserID: 7, MachineID: 1}
	finish := func(model, state string, when time.Time) {
		act := domain.Action{
			ID: 100, Type: domain.ActionTypeSessionSpawn, State: state, TargetToolAccountID: &accID,
			Parameters: json.RawMessage(`{"tool":"antigravity","model":"` + model + `"}`),
		}
		svc.updateFreeAccountBackoffAfterAction(context.Background(), actor, act, ActionResultInput{Error: "usage limit reached"}, nil, when)
	}
	paused := func(quota string) bool {
		return domain.ReadAccountBackoff(repo.accounts[0].Capabilities, quota) != nil
	}

	finish("gemini-3.1-pro", string(domain.ActionStateFailed), now)
	if !paused("gemini") || paused("claude-gpt") || paused("") {
		t.Fatalf("gemini refusal: %s", repo.accounts[0].Capabilities)
	}
	finish("claude-opus-5", string(domain.ActionStateFailed), now)
	finish("gemini-3.1-pro", string(domain.ActionStateDone), now.Add(time.Minute))
	if paused("gemini") || !paused("claude-gpt") {
		t.Fatalf("gemini success: %s", repo.accounts[0].Capabilities)
	}
	finish("a-model-nobody-declared", string(domain.ActionStateFailed), now)
	if !paused("") || paused("gemini") {
		t.Fatalf("unknown model: %s", repo.accounts[0].Capabilities)
	}
}
