package orchestration

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"odea/server/internal/domain"
)

// multiAccountItem is an opencode declaration with two accounts; fact is the
// raw parallel_accounts value sent, or "" when the connector does not send it.
func multiAccountItem(fact string) InstallationItemInput {
	caps := map[string]json.RawMessage{"present": json.RawMessage(`{}`)}
	if fact != "" {
		caps["parallel_accounts"] = json.RawMessage(fact)
	}
	return InstallationItemInput{
		Tool:         "opencode",
		Capabilities: caps,
		Accounts: []InstallationAccountInput{
			{Provider: "openai", AccountKey: "k1", AccountLabel: "one"},
			{Provider: "openai", AccountKey: "k2", AccountLabel: "two"},
		},
	}
}

// A declaration that does not send the fact yet, with two accounts, is accepted
// and keeps both accounts: only a declared "no" refuses at declaration.
func TestDeclarationWithoutTheFactKeepsTwoAccounts(t *testing.T) {
	t.Parallel()

	repo := &missingCredRepoStub{}
	svc := NewService(nil, Stores{AccountMerge: repo, ToolAccounts: repo, InstallAccounts: repo}, nil, nil, nil, nil, nil)
	actor := domain.Actor{Kind: domain.ActorMachine, MachineID: 1, UserID: 7}
	now := time.Date(2026, 12, 22, 18, 0, 0, 0, time.UTC)

	accID, kept, err := svc.resolveInstallationMultiAccountsInTx(context.Background(), actor, multiAccountItem(""), "opencode", now)
	if err != nil {
		t.Fatalf("declaration without the fact refused: %v", err)
	}
	if accID == nil || len(kept) != 2 {
		t.Fatalf("declaration kept (%v, %d accounts), want both accounts", accID, len(kept))
	}

	// A declared "no" with a second account is still refused at declaration.
	_, _, err = svc.resolveInstallationMultiAccountsInTx(context.Background(), actor, multiAccountItem("false"), "opencode", now)
	var ref *domain.Refusal
	if !errors.As(err, &ref) || ref.HTTPStatus() != 409 {
		t.Fatalf("declared no with two accounts = %v, want a 409 refusal", err)
	}
}
