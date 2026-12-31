package launch

import (
	"context"
	"net/http"
	"testing"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func keptKey(state domain.CredentialState) domain.ToolAccount {
	return domain.ToolAccount{ID: 7, OwnerUserID: 1, Provider: "anthropic", Label: "Alice key", Type: domain.AccountTypeAPI,
		BillingTier: domain.BillingTierFree, AccessMode: domain.AccessModeAPIKey,
		CredentialCustody: domain.CredentialCustodyOdeaManaged, CredentialState: state}
}

func TestARejectedLaunchOnARefusedKeyGoesOnElsewhere(t *testing.T) {
	for state, retried := range map[domain.CredentialState]bool{domain.CredentialStateRevokedByProvider: true, domain.CredentialStateUnverified: false} {
		fixture := chainFixture{accounts: []domain.ToolAccount{
			keptKey(state),
			{ID: 8, OwnerUserID: 1, Provider: "google", Type: domain.AccountTypeSubscription, BillingTier: domain.BillingTierFree, AutoPick: true},
		}}
		svc, repo, _ := chainEnvF(t, fixture, `{}`)
		accountID := int64(7)
		rejected := domain.Action{ID: 7, Type: domain.ActionTypeSessionSpawn, State: domain.ActionStateRejected,
			TargetToolAccountID: &accountID, Depth: 1,
			Parameters: []byte(`{"machine_id":10,"machine":"workstation","tool":"claude-code","model":"claude-sonnet-5-5","tool_account_id":7,"level":"standard","rank":20,"role":"Builder","thread_id":101,"choice":"odea"}`)}
		actor := domain.Actor{Kind: domain.ActorMachine, UserID: 1, MachineID: 10, MachineName: "workstation"}
		next, err := svc.retryLaunchOfUnusableKey(context.Background(), actor, rejected, "API key unavailable", svc.clock.Now())
		if err != nil {
			t.Fatalf("%s: %v", state, err)
		}
		if (next != nil) != retried || retried && (chainSpawnOf(repo) == nil || *next.TargetToolAccountID != 8) {
			t.Errorf("%s: next launch = %+v", state, next)
		}
	}
}

func TestALaunchByLevelWithOnlyARefusedKeySaysWhy(t *testing.T) {
	repo := &lot1aOrchRepo{
		installations: []domain.Installation{{ID: 1, MachineID: 10, MachineName: "nomade", Tool: "claude-code",
			Capabilities: []byte(`{"models":["claude-sonnet-5-5"]}`),
			Accounts:     []domain.InstallationAccount{{InstallationID: 1, ToolAccountID: 7, Provider: "anthropic", Models: []byte(`["claude-sonnet-5-5"]`)}}}},
		toolAccounts: []domain.ToolAccount{keptKey(domain.CredentialStateRevokedByProvider)},
	}
	machines := &lot1aMachineRepo{machines: map[string]domain.Machine{"nomade": {ID: 10, OwnerUserID: 1, Name: "nomade"}}}
	svc := newTestService(stubTxManager{}, lot1aStores(repo), lot1aAccountStores(repo), machines, &lot1aSessionRepo{}, nil,
		&recordingEventBus{}, &stubClock{})

	_, err := svc.LaunchSession(context.Background(), domain.Actor{Kind: domain.ActorOperator, UserID: 1, UserLogin: "owner"},
		LaunchSessionInput{Machine: "nomade", Level: "standard", Role: "Worker"})
	assertRefusal(t, err, http.StatusConflict, apiv3.CodeAccountCredentialUnavailable)
}
