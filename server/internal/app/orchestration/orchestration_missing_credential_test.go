package orchestration

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/domain"
	orchestrationports "odea/server/internal/ports/orchestration"
)

type missingCredRepoStub struct {
	orchestrationports.AccountMergeRepository
	orchestrationports.ToolAccountRepository
	orchestrationports.InstallationAccountsRepository
	facts        []domain.AccountMergeFacts
	upserted     []domain.ToolAccount
	syncedInstID int64
	syncedAccs   []domain.InstallationAccount
	syncCalled   bool
}

func (r *missingCredRepoStub) ListAccountMergeFacts(context.Context, int64, string) ([]domain.AccountMergeFacts, error) {
	return r.facts, nil
}

func (r *missingCredRepoStub) GetToolAccountByID(_ context.Context, id int64) (domain.ToolAccount, error) {
	return domain.ToolAccount{ID: id, Provider: "anthropic"}, nil
}

func (r *missingCredRepoStub) UpsertToolAccount(_ context.Context, acc domain.ToolAccount) (domain.ToolAccount, error) {
	acc.ID = int64(len(r.upserted) + 100)
	r.upserted = append(r.upserted, acc)
	return acc, nil
}

func (r *missingCredRepoStub) SyncInstallationAccounts(_ context.Context, instID int64, accounts []domain.InstallationAccount) error {
	r.syncCalled = true
	r.syncedInstID = instID
	r.syncedAccs = accounts
	return nil
}

func TestIsInstallationNotSpawnableMissingCredential(t *testing.T) {
	t.Parallel()

	if !IsInstallationNotSpawnable(domain.Installation{Tool: "claude-code", Capabilities: []byte(`{"credential_missing":true}`)}, nil) {
		t.Fatal("claude-code with credential_missing and no bound account must not be spawnable")
	}
	accID := int64(10)
	if IsInstallationNotSpawnable(domain.Installation{Tool: "claude-code", ToolAccountID: &accID, Capabilities: []byte(`{"credential_missing":true}`)}, nil) {
		t.Fatal("claude-code with ToolAccountID must be spawnable")
	}
	if IsInstallationNotSpawnable(domain.Installation{Tool: "opencode", Capabilities: []byte(`{"credential_missing":true}`)}, nil) {
		t.Fatal("keyless opencode without bound account must remain spawnable")
	}
}

func TestResolveInstallationLegacyAccountSkipsMissingCredential(t *testing.T) {
	t.Parallel()

	repo := &missingCredRepoStub{
		facts: []domain.AccountMergeFacts{{ID: 47, Key: "anthropic:org:user", Carried: true}},
	}
	svc := NewService(nil, Stores{
		AccountMerge:    repo,
		ToolAccounts:    repo,
		InstallAccounts: repo,
	}, nil, nil, nil, nil, nil)
	actor := domain.Actor{Kind: domain.ActorMachine, MachineID: 1, UserID: 7}

	// Credentialed provider without account_key: must neither bind to soleProviderAccount
	// nor create `<provider>:default`.
	accID, err := svc.resolveInstallationLegacyAccountInTx(context.Background(), actor, InstallationItemInput{Tool: "claude-code"}, "claude-code")
	if err != nil {
		t.Fatalf("resolveInstallationLegacyAccountInTx(claude-code): %v", err)
	}
	if accID != nil {
		t.Fatalf("expected nil accID for keyless claude-code, got %d", *accID)
	}
	if len(repo.upserted) != 0 {
		t.Fatalf("expected no UpsertToolAccount calls, got %+v", repo.upserted)
	}

	// Keyless provider without account_key: keeps resolving/creating default free account.
	repo.facts = nil
	openID, err := svc.resolveInstallationLegacyAccountInTx(context.Background(), actor, InstallationItemInput{Tool: "opencode"}, "opencode")
	if err != nil {
		t.Fatalf("resolveInstallationLegacyAccountInTx(opencode): %v", err)
	}
	if openID == nil || len(repo.upserted) != 1 || repo.upserted[0].Key != "opencode:default" || repo.upserted[0].BillingTier != domain.BillingTierFree {
		t.Fatalf("expected opencode:default free account, got id=%v upserted=%+v", openID, repo.upserted)
	}
}

func TestAttachInstallationAccountsClearsWhenUnbound(t *testing.T) {
	t.Parallel()

	repo := &missingCredRepoStub{}
	svc := NewService(nil, Stores{
		AccountMerge:    repo,
		ToolAccounts:    repo,
		InstallAccounts: repo,
	}, nil, nil, nil, nil, nil)
	saved := domain.Installation{
		ID:       55,
		Tool:     "claude-code",
		Accounts: []domain.InstallationAccount{{InstallationID: 55, ToolAccountID: 99}},
	}

	got, err := svc.attachInstallationAccountsInTx(context.Background(), saved, InstallationItemInput{Tool: "claude-code"}, nil, nil, time.Unix(100, 0))
	if err != nil {
		t.Fatalf("attachInstallationAccountsInTx: %v", err)
	}
	if !repo.syncCalled || repo.syncedInstID != 55 || len(repo.syncedAccs) != 0 {
		t.Fatalf("expected SyncInstallationAccounts(55, nil), got called=%v id=%d accs=%+v", repo.syncCalled, repo.syncedInstID, repo.syncedAccs)
	}
	if len(got.Accounts) != 0 {
		t.Fatalf("expected cleared Accounts on returned Installation, got %+v", got.Accounts)
	}
}

func TestMarshalInstallationCapsWithCredentialState(t *testing.T) {
	t.Parallel()

	b, err := marshalInstallationCapsWithCredentialState(nil, "claude-code", nil, nil)
	if err != nil || string(b) != `{"credential_missing":true}` {
		t.Fatalf("missing credential caps = (%s, %v), want {\"credential_missing\":true}", string(b), err)
	}
	accID := int64(5)
	b, err = marshalInstallationCapsWithCredentialState(nil, "claude-code", &accID, nil)
	if err != nil || string(b) != `{}` {
		t.Fatalf("bound credential caps = (%s, %v), want {}", string(b), err)
	}
	b, err = marshalInstallationCapsWithCredentialState(nil, "opencode", nil, nil)
	if err != nil || string(b) != `{}` {
		t.Fatalf("keyless caps = (%s, %v), want {}", string(b), err)
	}
}

func TestMissingSubscriptionInstallationOnlyForCredentialGap(t *testing.T) {
	accID := int64(7)
	missing := domain.Installation{Tool: "claude-code", Capabilities: []byte(`{"credential_missing":true}`)}
	bound := domain.Installation{Tool: "claude-code", ToolAccountID: &accID, Capabilities: []byte(`{"credential_missing":true}`)}
	plain := domain.Installation{Tool: "opencode"}

	if got := missingSubscriptionInstallation("claude-code", "claude-code", []domain.Installation{missing}, nil); got == nil {
		t.Fatal("claude-code without subscription must be named as missing subscription")
	}
	if got := missingSubscriptionInstallation("claude-code", "claude-code", []domain.Installation{bound, plain}, nil); got != nil {
		t.Fatal("a bound subscription must not be reported as missing")
	}
	if got := missingSubscriptionInstallation("opencode", "opencode", []domain.Installation{missing}, nil); got != nil {
		t.Fatal("a tool other than the requested one must not match")
	}
}

func TestMissingSubscriptionInstallationSkipsExcludedTool(t *testing.T) {
	missing := domain.Installation{Tool: "claude-code", Capabilities: []byte(`{"credential_missing":true}`)}
	excluded := []domain.InventoryChoice{{Kind: "tool", Key: "claude-code", State: "excluded"}}
	if got := missingSubscriptionInstallation("claude-code", "claude-code", []domain.Installation{missing}, excluded); got != nil {
		t.Fatal("an excluded tool with no subscription must keep the owner's decision as its reason, not a subscription one")
	}
}
