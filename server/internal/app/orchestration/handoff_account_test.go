package orchestration

import (
	"context"
	"errors"
	"testing"

	"odea/server/internal/domain"
)

const (
	keyedAccountID   = int64(30)
	keyedModel       = "anthropic/claude-sonnet-5-5"
	keyedTool        = "opencode"
	keyedOtherTool   = "claude-code"
	keyedModelsJSON  = `["anthropic/claude-sonnet-5-5"]`
	keyedInstallCaps = `{"state":"confirmed","models":["anthropic/claude-sonnet-5-5"]}`
)

// newKeyedHarness runs the session on an API-key account bound to OpenCode.
func newKeyedHarness(t *testing.T) *wakeTestHarness {
	t.Helper()
	harness := newWakeTestHarness(t, keyedModel, "high")
	accountID := keyedAccountID
	harness.repo.toolAccounts = append(harness.repo.toolAccounts, domain.ToolAccount{
		ID: accountID, OwnerUserID: 1, Provider: "anthropic", Label: "Work key", Key: "anthropic:api:0011",
		Type: domain.AccountTypeAPI, BillingTier: domain.BillingTierPaid,
	})
	harness.repo.installations = append(harness.repo.installations, domain.Installation{
		ID: 3, MachineID: 10, MachineName: "devbox", Tool: keyedTool, ToolAccountID: &accountID,
		Capabilities: []byte(keyedInstallCaps),
		Accounts:     []domain.InstallationAccount{{InstallationID: 3, ToolAccountID: accountID, Models: []byte(keyedModelsJSON)}},
	})
	harness.sess.Adapter, harness.sess.AgentType = keyedTool, keyedTool
	harness.sess.ToolAccountID = &accountID
	harness.sessions.sessions[harness.sess.ID] = harness.sess
	return harness
}

func wantAccount(t *testing.T, prep preparedHandoff, want int64) {
	t.Helper()
	if prep.TargetAccountID == nil || *prep.TargetAccountID != want {
		t.Fatalf("account = %v on %s, want %d", prep.TargetAccountID, prep.Tool, want)
	}
}

func TestHandoffStaysOnTheAPIKeyAccount(t *testing.T) {
	for _, trigger := range []string{domain.HandoffTriggerManual, domain.HandoffTriggerAuto} {
		harness := newKeyedHarness(t)
		prep, err := harness.svc.prepareHandoffLaunch(harness.ctx, harness.sess, RequestHandoffInput{TriggerKind: trigger})
		if err != nil {
			t.Fatal(err)
		}
		wantAccount(t, prep, keyedAccountID)
		if prep.Tool != keyedTool || prep.Model != keyedModel || prep.Arbitrated {
			t.Fatalf("%s: successor = %s %s, arbitrated %v", trigger, prep.Tool, prep.Model, prep.Arbitrated)
		}
	}
}

func TestHandoffLeavesAnUnusableAPIKeyAccount(t *testing.T) {
	harness := newKeyedHarness(t)
	_ = harness.repo.UpsertMachineAccountAccess(harness.ctx, domain.MachineAccountAccess{
		MachineID: harness.sess.MachineID, ToolAccountID: keyedAccountID,
		State: domain.AccessStateRefused, ReasonCode: domain.AccessReasonKeyRefusedByProvider,
	})
	kept, err := harness.svc.handoffAccount(harness.ctx, harness.sess, RequestHandoffInput{}, keyedTool, keyedModel)
	if err != nil || kept != nil {
		t.Fatalf("inherited = %+v, %v; want the arbitration to choose", kept, err)
	}
	_, err = harness.svc.handoffAccount(harness.ctx, harness.sess, RequestHandoffInput{ToolAccountID: keyedAccountID}, keyedTool, keyedModel)
	var ref *domain.Refusal
	if !errors.As(err, &ref) {
		t.Fatalf("named account = %v, want a refusal", err)
	}
}

func TestHandoffRefusesAnAccountItCannotUse(t *testing.T) {
	harness := newKeyedHarness(t)
	for name, in := range map[string]RequestHandoffInput{
		"unknown":               {ToolAccountID: 999},
		"not bound to the tool": {ToolAccountID: keyedAccountID, Tool: keyedOtherTool},
		"model not served":      {ToolAccountID: keyedAccountID, Model: "anthropic/other"},
	} {
		_, err := harness.svc.prepareHandoffLaunch(harness.ctx, harness.sess, in)
		var ref *domain.Refusal
		if !errors.As(err, &ref) {
			t.Errorf("%s: %v, want a refusal", name, err)
		}
	}
}

func TestStoredHandoffKeepsItsAccount(t *testing.T) {
	stored := handoffParameters{Tool: keyedTool, Model: keyedModel, ToolAccountID: keyedAccountID}
	replays := map[string]func(*wakeTestHarness) (preparedHandoff, error){
		"deposit": func(harness *wakeTestHarness) (preparedHandoff, error) {
			actor := domain.Actor{Kind: domain.ActorOperator, UserID: 1}
			return harness.svc.prepareHandoffDepositLaunch(harness.ctx, actor, harness.sess, domain.Handoff{}, stored)
		},
		"rescue": func(harness *wakeTestHarness) (preparedHandoff, error) {
			return harness.svc.rescueHandoffSetup(harness.ctx, harness.sess, domain.Handoff{}, stored)
		},
	}
	for name, replay := range replays {
		prep, err := replay(newKeyedHarness(t))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		wantAccount(t, prep, keyedAccountID)
	}
}

func TestHibernationStoresTheAccount(t *testing.T) {
	harness := newKeyedHarness(t)
	prep, err := harness.svc.keptSetupHandoff(harness.ctx, harness.sess)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := harness.svc.buildRequestHandoffParams(harness.ctx, harness.sess, prep, RequestHandoffInput{}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := readHandoffParameters(raw).ToolAccountID; got != keyedAccountID {
		t.Fatalf("stored account = %d, want %d", got, keyedAccountID)
	}
}

func TestStoredSubscriptionSetAsideIsArbitratedAgain(t *testing.T) {
	harness := newWakeTestHarness(t, "claude-sonnet-5-5", "high")
	stored := handoffParameters{Tool: keyedOtherTool, Model: "claude-sonnet-5-5", ToolAccountID: harness.anthID}
	kept, err := harness.svc.storedHandoffAccount(context.Background(), harness.sess, stored)
	if err != nil || kept != harness.anthID {
		t.Fatalf("usable = %d, %v", kept, err)
	}
	harness.repo.toolAccounts[0].Suspended = true
	if kept, err = harness.svc.storedHandoffAccount(context.Background(), harness.sess, stored); err != nil || kept != 0 {
		t.Fatalf("suspended = %d, %v; want none", kept, err)
	}
}

func TestAReportRecordsWhatTheMachineCanUse(t *testing.T) {
	const machineID = int64(10)
	harness := newKeyedHarness(t)
	acc := harness.repo.toolAccounts[len(harness.repo.toolAccounts)-1]
	report := func(code string, deferred bool) *domain.MachineAccountAccess {
		t.Helper()
		item := ConnectorToolAccountInput{ErrorCode: code, Deferred: deferred}
		if err := harness.svc.recordObservedAccess(harness.ctx, machineID, acc, item, harness.now); err != nil {
			t.Fatal(err)
		}
		access, _ := harness.repo.FindMachineAccountAccess(harness.ctx, machineID, acc.ID)
		return access
	}
	if got := report("auth_failed", false); got == nil || got.State != domain.AccessStateRefused {
		t.Fatalf("refused key = %+v", got)
	}
	if got := report("", true); got.State != domain.AccessStateRefused {
		t.Fatalf("a deferred reading proves nothing, got %+v", got)
	}
	if got := report("", false); got.State != domain.AccessStateReady {
		t.Fatalf("read again = %+v", got)
	}
	acc.CredentialCustody = domain.CredentialCustodyOdeaManaged
	if got := report("auth_failed", false); got.State != domain.AccessStateReady {
		t.Fatalf("Odea answers for its own keys, got %+v", got)
	}
}
