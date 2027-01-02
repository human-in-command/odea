package launch

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

const reliefParams = `{"machine_id":10,"tool":"opencode","model":"opencode/muse-ember-1.1-free","tool_account_id":8,"provider":"opencode","role":"Builder","thread_id":101,"origin_thread_id":101,"level":"standard","instruction":"carry on","credit_switch":true,"rescue":true,"predecessor_id":4,"predecessor_session_id":4,"handoff_id":6055,"from_provider":"anthropic","unavailable_cause":"exhausted"}`

type reliefSessions struct{ *chainSessions }

func (r reliefSessions) GetSessionByID(_ context.Context, id int64) (domain.SessionDetail, error) {
	left := int64(7)
	if id == 4 {
		return domain.SessionDetail{Session: domain.Session{ID: 4, ToolAccountID: &left}}, nil
	}
	return domain.SessionDetail{
		Session: domain.Session{ID: 5, AgentID: 3, Code: "abcde", SessionKey: "key", Adapter: "opencode"}, MachineID: 10, MachineName: "workstation",
	}, nil
}

func reliefEnv(t *testing.T, params string, accounts []domain.ToolAccount) (*Service, *turnFailureRepo, *chainSessions) {
	t.Helper()
	stamp := func(minute, second int) time.Time { return time.Date(2026, 12, 31, 14, minute, second, 0, time.UTC) }
	fixture := chainFixture{
		installations: []domain.Installation{
			{ID: 1, MachineID: 10, Tool: "opencode", Capabilities: []byte(`{"models":["opencode/muse-ember-1.1-free"]}`),
				Accounts: []domain.InstallationAccount{{ToolAccountID: 8, Models: []byte(`["opencode/muse-ember-1.1-free"]`)}}},
			{ID: 2, MachineID: 10, Tool: "gemini", Capabilities: []byte(`{"models":["gemini-4-neon-medium"]}`),
				Accounts: []domain.InstallationAccount{{ToolAccountID: 9, Models: []byte(`["gemini-4-neon-medium"]`)}}},
			{ID: 3, MachineID: 10, Tool: "claude-code", Capabilities: []byte(`{"models":["claude-sonnet-5-5"]}`),
				Accounts: []domain.InstallationAccount{{ToolAccountID: 7, Models: []byte(`["claude-sonnet-5-5"]`)}}},
		},
		accounts: accounts,
	}
	if fixture.accounts == nil {
		fixture.accounts = []domain.ToolAccount{
			{ID: 8, OwnerUserID: 1, Provider: "opencode", Type: domain.AccountTypeSubscription, BillingTier: domain.BillingTierFree},
			{ID: 9, OwnerUserID: 1, Provider: "google", Type: domain.AccountTypeSubscription, BillingTier: domain.BillingTierFree},
		}
	}
	svc, repo, sessions := chainEnvF(t, fixture, params)
	svc.clock = spawnCatalogTestClock{now: stamp(4, 54)}
	finished := stamp(4, 43)
	repo.spawn.RequestedAt, repo.spawn.FinishedAt = stamp(4, 41), &finished
	sessions.sess.AgentID, sessions.sess.Adapter, sessions.sess.Model = 3, "opencode", "opencode/muse-ember-1.1-free"
	sessions.sess.StartedAt = stamp(4, 41)
	svc.sessions = reliefSessions{sessions}
	return svc, repo, sessions
}

func reportRefusal(t *testing.T, svc *Service) {
	t.Helper()
	report := TurnFailureInput{SessionKey: "key", Cause: "Free usage limit reached", Kind: "quota", FirstTurn: true}
	conn := domain.Actor{Kind: domain.ActorMachine, UserID: 1, MachineID: 10, MachineName: "workstation"}
	if _, err := svc.ReportTurnFailure(context.Background(), conn, report); err != nil {
		t.Fatal(err)
	}
}

func assertRelaunched(t *testing.T, repo *turnFailureRepo) {
	t.Helper()
	next := chainSpawnOf(repo)
	if next == nil || len(repo.createdActions) != 1 {
		t.Fatalf("want one new launch, got %+v", repo.createdActions)
	}
	if next.TargetToolAccountID == nil || *next.TargetToolAccountID != 9 {
		t.Errorf("new launch account = %v, want 9", next.TargetToolAccountID)
	}
	if len(repo.relays) != 1 {
		t.Fatalf("want one handoff from the refused session, got %+v", repo.relays)
	}
	relay := repo.relays[0]
	if relay.SessionID != 5 || relay.AgentID != 3 || relay.HandoffNote != "carry on" || relay.State != domain.HandoffStateLaunch ||
		relay.ActionID == nil || *relay.ActionID != next.ID {
		t.Errorf("handoff = %+v", relay)
	}
	params, _ := apiv3.DecodeActionParameters[apiv3.SpawnParameters](next.Parameters)
	if params.HandoffID == nil || *params.HandoffID != relay.ID || !params.CreditSwitch ||
		params.Instruction == nil || *params.Instruction != "carry on" || params.PredecessorID == nil || *params.PredecessorID != 5 {
		t.Errorf("new launch parameters = %s", next.Parameters)
	}
}

func TestRefusedReliefSuccessorIsRelaunchedOnce(t *testing.T) {
	svc, repo, sessions := reliefEnv(t, reliefParams, nil)
	reportRefusal(t, svc)
	reportRefusal(t, svc)
	assertRelaunched(t, repo)
	if len(sessions.closed) != 0 {
		t.Errorf("the machine closes the refused session, not the server: %+v", sessions.closed)
	}
}

func TestRefusedReliefSuccessorAlreadyClosedIsRelaunched(t *testing.T) {
	svc, repo, sessions := reliefEnv(t, reliefParams, nil)
	sessions.sess = nil
	repo.ended = 5
	reportRefusal(t, svc)
	reportRefusal(t, svc)
	assertRelaunched(t, repo)
}

func TestRefusedReliefSuccessorWithOnlyTheLeftAccountIsSaidOnce(t *testing.T) {
	svc, repo, _ := reliefEnv(t, reliefParams, []domain.ToolAccount{
		{ID: 7, OwnerUserID: 1, Provider: "anthropic", Type: domain.AccountTypeSubscription, BillingTier: domain.BillingTierPaid},
		{ID: 8, OwnerUserID: 1, Provider: "opencode", Type: domain.AccountTypeSubscription, BillingTier: domain.BillingTierFree},
	})
	reportRefusal(t, svc)
	reportRefusal(t, svc)
	if len(repo.createdActions) != 0 || len(repo.relays) != 0 || len(repo.sysMsgs) != 1 {
		t.Errorf("actions %+v, handoffs %+v, lines %+v", repo.createdActions, repo.relays, repo.sysMsgs)
	}
}

func rejectReliefLaunch(t *testing.T, svc *Service, repo *turnFailureRepo, rejected domain.Action) {
	t.Helper()
	rejected.FinishedAt = nil
	repo.spawn = rejected
	repo.actions[rejected.ID] = rejected
	_, _, retried, _, _, err := svc.completeActionResultTx(context.Background(),
		domain.Actor{Kind: domain.ActorMachine, UserID: 1, MachineID: 10, MachineName: "workstation"},
		rejected, domain.ActionStateRejected, []byte(`{}`), ActionResultInput{Detail: "the key does not open"}, nil, false, svc.clock.Now())
	if err != nil {
		t.Fatal(err)
	}
	if retried != nil && retried.ID == rejected.ID {
		t.Fatalf("the rejected launch came back: %+v", retried)
	}
}

func TestReliefLaunchRejectedForAnUnusableKeyIsRelaunchedUntilNothingIsLeft(t *testing.T) {
	broken := func(id int64, provider string) domain.ToolAccount {
		return domain.ToolAccount{ID: id, OwnerUserID: 1, Provider: provider, Type: domain.AccountTypeSubscription,
			BillingTier: domain.BillingTierFree, CredentialState: domain.CredentialStateExhausted,
			CredentialCustody: domain.CredentialCustodyOdeaManaged}
	}
	accounts := []domain.ToolAccount{broken(8, "opencode"),
		{ID: 9, OwnerUserID: 1, Provider: "google", Type: domain.AccountTypeSubscription, BillingTier: domain.BillingTierFree}}
	svc, repo, _ := reliefEnv(t, reliefParams, accounts)
	account, handoff := int64(8), int64(6055)
	first := repo.spawn
	first.TargetToolAccountID, first.State = &account, domain.ActionStateRequested
	repo.relays = []domain.Handoff{{ID: handoff, SessionID: 4, State: domain.HandoffStateLaunch, ActionID: &first.ID}}

	rejectReliefLaunch(t, svc, repo, first)
	next := chainSpawnOf(repo)
	if next == nil || next.TargetToolAccountID == nil || *next.TargetToolAccountID != 9 {
		t.Fatalf("want a new launch on account 9, got %+v", repo.createdActions)
	}
	if relay := repo.relays[0]; len(repo.relays) != 1 || relay.ActionID == nil || *relay.ActionID != next.ID || len(repo.sysMsgs) != 0 {
		t.Errorf("handoffs %+v, lines %+v", repo.relays, repo.sysMsgs)
	}
	params, _ := apiv3.DecodeActionParameters[apiv3.SpawnParameters](next.Parameters)
	if params.HandoffID == nil || *params.HandoffID != handoff || !params.CreditSwitch || params.Role == nil || *params.Role != "Builder" {
		t.Errorf("new launch parameters = %s", next.Parameters)
	}

	accounts[0].CredentialState = ""
	accounts[1] = broken(9, "google")
	rejectReliefLaunch(t, svc, repo, *next)
	if len(repo.createdActions) != 1 || len(repo.sysMsgs) != 1 {
		t.Errorf("actions %+v, lines %+v", repo.createdActions, repo.sysMsgs)
	}
}
