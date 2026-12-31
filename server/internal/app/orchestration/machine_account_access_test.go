package orchestration

import (
	"errors"
	"strings"
	"testing"

	"odea/server/internal/domain"
)

const keyInjectedCaps = `{"state":"confirmed","models":["anthropic/claude-sonnet-5-5"],"accepted_access":[{"provider":"anthropic","access_mode":"api_key","delivery":"per_process_env"}]}`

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

func TestManagedAccountWithoutLinkSaysWhy(t *testing.T) {
	harness := newKeyedHarness(t)
	acc := domain.ToolAccount{
		ID: keyedAccountID, Provider: "anthropic", Label: "Work key", Type: domain.AccountTypeAPI, AccessMode: domain.AccessModeAPIKey,
		CredentialCustody: domain.CredentialCustodyOdeaManaged, CredentialState: domain.CredentialStateAbsent,
	}
	insts := []domain.Installation{{ID: 3, MachineID: 10, Tool: keyedTool, Capabilities: []byte(keyInjectedCaps)}}
	why := func(acc domain.ToolAccount, tool string) string {
		t.Helper()
		ref, err := harness.svc.unboundAccountRefusal(harness.ctx, acc, insts, tool, 10, "devbox")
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
