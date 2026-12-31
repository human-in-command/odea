package orchestration

import (
	"context"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
)

const keyInjectedCaps = `{"state":"confirmed","models":["anthropic/claude-sonnet-5-5"],"accepted_access":[{"provider":"anthropic","access_mode":"api_key","delivery":"per_process_env"}]}`

const (
	keyedAccountID = int64(30)
	keyedTool      = "opencode"
	keyedOtherTool = "claude-code"
)

type liveSessionEnv struct {
	ctx  context.Context
	now  time.Time
	repo *lot1aOrchRepo
	sess domain.SessionDetail
	svc  *Service
}

func newLiveSessionEnv() *liveSessionEnv {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	paid := int64(10)
	repo := &lot1aOrchRepo{
		installations: []domain.Installation{{
			ID: 1, MachineID: 10, MachineName: "devbox", Tool: "claude-code", ToolAccountID: &paid,
			Capabilities: []byte(`{"state":"confirmed"}`),
		}},
		toolAccounts: []domain.ToolAccount{
			{ID: paid, OwnerUserID: 1, Provider: "anthropic", Label: "Claude", Type: domain.AccountTypeSubscription, BillingTier: domain.BillingTierPaid},
			{ID: keyedAccountID, OwnerUserID: 1, Provider: "anthropic", Label: "Work key", Key: "anthropic:api:0011", Type: domain.AccountTypeAPI, BillingTier: domain.BillingTierPaid},
		},
	}
	sess := domain.SessionDetail{
		Session:   domain.Session{ID: 601, AgentID: 11, Code: "s601w", Adapter: "claude-code", LastSeenAt: now},
		AgentName: "dev", AgentType: "claude-code", MachineID: 10, MachineName: "devbox", OwnerUserID: 1,
	}
	machines := &lot1aMachineRepo{machines: map[string]domain.Machine{"devbox": {ID: 10, OwnerUserID: 1, Name: "devbox"}}}
	sessions := &lot1aSessionRepo{sessions: map[int64]domain.SessionDetail{sess.ID: sess}}
	svc := NewService(stubTxManager{}, lot1aStores(repo), machines, sessions, nil, &recordingEventBus{}, &stubClock{now: now})
	return &liveSessionEnv{ctx: context.Background(), now: now, repo: repo, sess: sess, svc: svc}
}

func TestManagedAccountWithoutLinkSaysWhy(t *testing.T) {
	harness := newLiveSessionEnv()
	acc := domain.ToolAccount{
		ID: keyedAccountID, Provider: "anthropic", Label: "Work key", Type: domain.AccountTypeAPI, AccessMode: domain.AccessModeAPIKey,
		CredentialCustody: domain.CredentialCustodyOdeaManaged, CredentialState: domain.CredentialStateAbsent,
	}
	insts := []domain.Installation{{ID: 3, MachineID: 10, Tool: keyedTool, Capabilities: []byte(keyInjectedCaps)}}
	why := func(acc domain.ToolAccount, tool string) string {
		t.Helper()
		ref, err := harness.svc.UnboundAccountRefusal(harness.ctx, acc, insts, tool, 10, "devbox")
		if err != nil || ref == nil {
			t.Fatalf("refusal = %v, %v", ref, err)
		}
		return ref.Why
	}
	if got := why(acc, keyedTool); !strings.Contains(got, "no key") {
		t.Errorf("removed key = %q", got)
	}
	acc.CredentialState = domain.CredentialStateUnverified
	harness.repo.choices = []domain.InventoryChoice{{Kind: "tool_account", Key: "30", State: "excluded"}}
	if got := why(acc, keyedTool); !strings.Contains(got, "not allowed") {
		t.Errorf("excluded machine = %q", got)
	}
	if got := why(acc, keyedOtherTool); !strings.Contains(got, "not available") {
		t.Errorf("tool not installed = %q", got)
	}
}

func TestAReportRecordsWhatTheMachineCanUse(t *testing.T) {
	const machineID = int64(10)
	harness := newLiveSessionEnv()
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
