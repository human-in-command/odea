package launch

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"odea/server/internal/domain"
)

func TestANamedToolTakesAModelDeclaredByItsAccount(t *testing.T) {
	const model = "anthropic/claude-sonnet-5-6"
	repo := &lot1aOrchRepo{
		installations: []domain.Installation{{
			ID: 1, MachineID: 10, MachineName: "nomade", Tool: "opencode",
			Capabilities: []byte(`{"state":"confirmed","accepted_access":[{"provider":"anthropic","access_mode":"api_key","delivery":"per_process_env"}]}`),
			Accounts:     []domain.InstallationAccount{{InstallationID: 1, ToolAccountID: 101, Provider: "anthropic", Models: json.RawMessage(`["` + model + `"]`)}},
		}},
		toolAccounts: []domain.ToolAccount{{
			ID: 101, OwnerUserID: 1, Provider: "anthropic", Label: "Alice key", Type: domain.AccountTypeAPI, AccessMode: domain.AccessModeAPIKey,
			BillingTier: domain.BillingTierPaid, Key: "anthropic:odea:alice",
		}},
	}
	machines := &lot1aMachineRepo{machines: map[string]domain.Machine{"nomade": {ID: 10, OwnerUserID: 1, Name: "nomade"}}}
	svc := newTestService(stubTxManager{}, lot1aStores(repo), lot1aAccountStores(repo), machines, &lot1aSessionRepo{}, nil,
		&recordingEventBus{}, &stubClock{now: time.Date(2026, 12, 31, 11, 0, 0, 0, time.UTC)})

	res, err := svc.LaunchSession(context.Background(), domain.Actor{Kind: domain.ActorOperator, UserID: 1, UserLogin: "owner"},
		LaunchSessionInput{Machine: "nomade", Tool: "opencode", Level: "advanced", Role: "Worker"})
	if err != nil {
		t.Fatalf("LaunchSession: %v", err)
	}
	if res.ChosenModel != model {
		t.Fatalf("model = %q, fallback = %+v", res.ChosenModel, res.LevelFallback)
	}
}
