package launch

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"odea/server/internal/domain"
)

func TestAReadingElsewhereDoesNotKeepAMachineFromLaunching(t *testing.T) {
	half := 50.0
	repo := &lot1aOrchRepo{}
	repo.installations = []domain.Installation{{
		ID: 1, MachineID: 10, MachineName: "nomade", Tool: "claude-code",
		Accounts: []domain.InstallationAccount{{InstallationID: 1, ToolAccountID: 1, Provider: "anthropic"}},
	}}
	for id, key := range map[int64]string{1: "anthropic:linked", 2: "anthropic:default"} {
		repo.toolAccounts = append(repo.toolAccounts, domain.ToolAccount{
			ID: id, OwnerUserID: 1, Provider: "anthropic", Label: "Alice", Type: domain.AccountTypeSubscription,
			BillingTier: domain.BillingTierPaid, Key: key,
		})
	}
	repo.quotas = []domain.QuotaWindow{{ToolAccountID: 2, WindowName: "5h", Utilization: &half}}
	machines := &lot1aMachineRepo{machines: map[string]domain.Machine{"nomade": {ID: 10, OwnerUserID: 1, Name: "nomade"}}}
	svc := newTestService(stubTxManager{}, lot1aStores(repo), lot1aAccountStores(repo), machines, &lot1aSessionRepo{}, nil,
		&recordingEventBus{}, &stubClock{now: time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)})

	res, err := svc.LaunchSession(context.Background(), domain.Actor{Kind: domain.ActorOperator, UserID: 1, UserLogin: "owner"},
		LaunchSessionInput{Machine: "nomade", Role: "Worker"})
	if err != nil || res.ChosenTool != "claude-code" {
		t.Errorf("tool = %q, err = %v", res.ChosenTool, err)
	}
}

func TestALaunchNamingNoToolStartsBeforeAnyReading(t *testing.T) {
	for name, capabilities := range map[string][]byte{
		"created without capabilities": nil,
		"first reading missed":         []byte(`{"missing":{"odea/account.quota.read":"not signed in"},"missing_codes":{"odea/account.quota.read":"auth_failed"}}`),
	} {
		repo := &lot1aOrchRepo{}
		for id, seed := range map[int64][3]string{1: {"claude-code", "anthropic", "claude-sonnet-5-5"}, 2: {"gemini", "google", "gemini-4-hydrogen-medium"}} {
			repo.installations = append(repo.installations, domain.Installation{
				ID: id, MachineID: 10, MachineName: "nomade", Tool: seed[0], Capabilities: []byte(`{"models":["` + seed[2] + `"]}`),
				Accounts: []domain.InstallationAccount{{InstallationID: id, ToolAccountID: id, Provider: seed[1], Models: json.RawMessage(`["` + seed[2] + `"]`)}},
			})
			repo.toolAccounts = append(repo.toolAccounts, domain.ToolAccount{
				ID: id, OwnerUserID: 1, Provider: seed[1], Label: "Alice", Type: domain.AccountTypeSubscription,
				BillingTier: domain.BillingTierPaid, Key: seed[1] + ":default", Capabilities: capabilities,
			})
		}
		machines := &lot1aMachineRepo{machines: map[string]domain.Machine{"nomade": {ID: 10, OwnerUserID: 1, Name: "nomade"}}}
		svc := newTestService(stubTxManager{}, lot1aStores(repo), lot1aAccountStores(repo), machines, &lot1aSessionRepo{}, nil,
			&recordingEventBus{}, &stubClock{now: time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)})

		res, err := svc.LaunchSession(context.Background(), domain.Actor{Kind: domain.ActorOperator, UserID: 1, UserLogin: "owner"},
			LaunchSessionInput{Machine: "nomade", Role: "Worker"})
		if err != nil || res.ChosenTool == "" {
			t.Errorf("%s: tool = %q, err = %v", name, res.ChosenTool, err)
		}
	}
}
