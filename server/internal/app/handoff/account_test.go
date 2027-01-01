package handoff

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

const (
	keyedAccountID   = int64(30)
	keyedModel       = "anthropic/claude-sonnet-5-5"
	keyedTool        = "opencode"
	keyedOtherTool   = "claude-code"
	keyedModelsJSON  = `["anthropic/claude-sonnet-5-5"]`
	keyedInstallCaps = `{"state":"confirmed","models":["anthropic/claude-sonnet-5-5"]}`
)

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

func TestAccountAccessHonorsAnExcludedMachine(t *testing.T) {
	harness := newKeyedHarness(t)
	named := RequestHandoffInput{ToolAccountID: keyedAccountID}
	if kept, err := harness.svc.handoffAccount(harness.ctx, harness.sess, named, keyedTool, keyedModel); err != nil || kept == nil {
		t.Fatalf("allowed by default = %+v, %v", kept, err)
	}
	harness.repo.choices = []domain.InventoryChoice{{Kind: "tool_account", Key: "anthropic:api:0011", State: "excluded"}}
	_, err := harness.svc.handoffAccount(harness.ctx, harness.sess, named, keyedTool, keyedModel)
	var ref *domain.Refusal
	if !errors.As(err, &ref) || !strings.Contains(ref.Why, "not allowed") {
		t.Fatalf("excluded machine = %v, want a refusal that says so", err)
	}
}

func newStatedCreditHarness(t *testing.T) *wakeTestHarness {
	t.Helper()
	harness := newKeyedHarness(t)
	stateMonthlyCredit(&harness.repo.toolAccounts[len(harness.repo.toolAccounts)-1])
	harness.repo.installations[0].Capabilities = []byte(`{"state":"confirmed","models":["claude-sonnet-5-5"]}`)
	return harness
}

func stateMonthlyCredit(acc *domain.ToolAccount) {
	acc.UnusedCredit, acc.CreditPerMonthUSD, acc.CreditRenewsOn = apiv3.UnusedCreditLost, 100, "2027-01-01"
}

func prepareAutoHandoff(t *testing.T, harness *wakeTestHarness, request RequestHandoffInput) preparedHandoff {
	t.Helper()
	request.TriggerKind, request.UnknownRank = domain.HandoffTriggerAuto, domain.StandardRank
	prep, err := harness.svc.prepareHandoffLaunch(harness.ctx, harness.sess, request)
	if err != nil {
		t.Fatal(err)
	}
	return prep
}

func TestHandoffChoosesAgainForAKeyWithStatedCredit(t *testing.T) {
	prep := prepareAutoHandoff(t, newStatedCreditHarness(t), RequestHandoffInput{})
	if prep.TargetAccountID == nil || *prep.TargetAccountID == keyedAccountID || !prep.Arbitrated {
		t.Fatalf("account = %v on %s, want a subscription chosen again", prep.TargetAccountID, prep.Tool)
	}
}

func newTwoPaidKeysHarness(t *testing.T) *wakeTestHarness {
	t.Helper()
	harness := newStatedCreditHarness(t)
	const otherKeyID = int64(31)
	other := harness.repo.toolAccounts[len(harness.repo.toolAccounts)-1]
	other.ID, other.Label, other.Key = otherKeyID, "Second key", "anthropic:api:0022"
	harness.repo.toolAccounts = append(harness.repo.toolAccounts, other)
	last := &harness.repo.installations[len(harness.repo.installations)-1]
	last.Accounts = append([]domain.InstallationAccount{
		{InstallationID: last.ID, ToolAccountID: otherKeyID, Models: []byte(keyedModelsJSON)},
	}, last.Accounts...)
	harness.repo.toolAccounts[0].Suspended, harness.repo.toolAccounts[1].Suspended = true, true
	full, resets := 100.0, harness.now.Add(time.Hour)
	harness.repo.quotas = []domain.QuotaWindow{
		{ToolAccountID: keyedAccountID, WindowName: "5h", Utilization: &full, MeasuredAt: harness.now, ResetsAt: &resets},
	}

	return harness
}

func TestHandoffNeverMovesToAnotherPaidKey(t *testing.T) {
	wantAccount(t, prepareAutoHandoff(t, newTwoPaidKeysHarness(t), RequestHandoffInput{}), keyedAccountID)
}

func TestWakeNeverMovesToAnotherPaidKey(t *testing.T) {
	harness := newTwoPaidKeysHarness(t)
	models := []byte(`["claude-sonnet-5-5"]`)
	harness.repo.installations[0].Accounts = []domain.InstallationAccount{
		{InstallationID: 1, ToolAccountID: harness.anthID, Models: models},
		{InstallationID: 1, ToolAccountID: 31, Models: models},
		{InstallationID: 1, ToolAccountID: keyedAccountID, Models: models},
	}
	room, resets := 10.0, harness.now.Add(time.Hour)
	harness.repo.quotas = append(harness.repo.quotas, domain.QuotaWindow{ToolAccountID: 31, WindowName: "5h", Utilization: &room, MeasuredAt: harness.now, ResetsAt: &resets})
	stored := handoffParameters{Level: "advanced"}
	prep, err := harness.svc.wakeSetup(harness.ctx, harness.sess, domain.Handoff{TriggerKind: domain.HandoffTriggerHibernate}, stored)
	if !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("wake on account %v = %v, want it to stay asleep on its own key", prep.TargetAccountID, err)
	}
}

func TestSetAsideChoiceNeverMovesToAnotherPaidKey(t *testing.T) {
	harness := newTwoPaidKeysHarness(t)
	prep := preparedHandoff{Tool: keyedOtherTool, Model: "claude-sonnet-5-5", LaunchChoice: domain.ChoiceOdea}
	stored := handoffParameters{ToolAccountID: harness.anthID}
	again, err := harness.svc.rearbitrateSetAsideChoice(harness.ctx, harness.sess, domain.Handoff{TriggerKind: domain.HandoffTriggerAuto}, &prep, stored, "standard")
	if err != nil || !again {
		t.Fatalf("rearbitrated = %v, %v", again, err)
	}
	wantAccount(t, prep, keyedAccountID)
}

func TestHandoffKeepsANamedKeyWithStatedCredit(t *testing.T) {
	prep := prepareAutoHandoff(t, newStatedCreditHarness(t), RequestHandoffInput{ToolAccountID: keyedAccountID})
	wantAccount(t, prep, keyedAccountID)
}
