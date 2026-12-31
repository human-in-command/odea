package pi

import (
	"errors"
	"strings"
	"testing"

	"odea/connector/internal/contract"
	"odea/connector/internal/tools/turnspine"
	"odea/shared/apiv3"
)

func TestManagedKeyInPiFromLaunchToRevocation(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "inherited-value-000")
	bench := newFakePiBench(t)
	agent := bench.agent
	var asked []contract.CredentialRequest
	current := contract.LeasedCredential{Secret: contract.NewAccountSecret(bench.rawKeyOne), Fingerprint: "fp-1"}
	var refusal error
	agent.WireTurnCredentials(func(request contract.CredentialRequest) (contract.LeasedCredential, error) {
		asked = append(asked, request)
		return current, refusal
	})
	launch := contract.Launch{
		Folder: bench.repo, Provider: "google", Model: "google/gemini-2.5-pro", Instruction: "hi", Action: 5, ToolAccountID: 30,
		AccountKey: "google:odea:1", AccountType: string(apiv3.ToolAccountTypeAPI),
		AccessMode: apiv3.AccessModeAPIKey, Payer: apiv3.AllowancePayerPaid, CredentialCustody: apiv3.CredentialCustodyOdeaManaged,
	}
	session, err := agent.Launch(launch)
	if err != nil {
		t.Fatal(err)
	}
	bench.waitFirstDone(t, agent, session.SessionKey)
	current = contract.LeasedCredential{Secret: contract.NewAccountSecret(bench.rawKeyTwo), Fingerprint: "fp-2"}
	batch := []turnspine.Entry{{ID: "m1", Thread: "1", Text: "next"}}
	if got := agent.RunBatch(session.SessionKey, batch); got.Outcome != turnspine.TurnEntered {
		t.Fatalf("wake after a rotation = %+v", got)
	}
	var tags []string
	for _, turn := range bench.snapshotInvocations() {
		if turn.mode == "turn" {
			tags = append(tags, turn.keyTag)
		}
	}
	if len(tags) != 2 || !strings.HasPrefix(tags[0], "key1:") || !strings.HasPrefix(tags[1], "key2:") {
		t.Fatalf("keys of the turns = %v", tags)
	}
	if len(asked) != 2 || asked[0].Purpose != apiv3.CredentialLeaseLaunch || asked[1].Purpose != apiv3.CredentialLeaseWake {
		t.Fatalf("asked = %+v", asked)
	}

	bench.setBehavior("refused")
	if got := agent.RunBatch(session.SessionKey, batch); got.Outcome != turnspine.TurnGaveUp {
		t.Fatalf("key refused by the provider = %+v, want given up", got)
	}
	bench.turnsMu.Lock()
	last := bench.turns[len(bench.turns)-1]
	bench.turnsMu.Unlock()
	if !last.CredentialRefused || last.CredentialFingerprint != "fp-2" {
		t.Fatalf("reported = %+v", last)
	}
	refusal = &contract.CredentialRefusal{Reason: "API key unavailable: suspended"}
	before := len(bench.snapshotInvocations())
	if got := agent.RunBatch(session.SessionKey, batch); got.Outcome != turnspine.TurnGaveUp || len(bench.snapshotInvocations()) != before {
		t.Fatalf("suspended account = %+v, or pi ran", got)
	}
	agent.Jobs.Wait()
	assertNoKeyLeakInBench(t, bench)

	refusal = nil
	agent.readAuth = func() map[string]bool { return map[string]bool{"google": true} }
	var refused *contract.Refusal
	if _, err := agent.Launch(launch); !errors.As(err, &refused) || refused.Code != apiv3.CodeAccountCredentialUnavailable {
		t.Errorf("launch over pi's own credential = %v", err)
	}
}

func TestManagedCatalogNeedsNoKey(t *testing.T) {
	bench := newFakePiBench(t)
	bench.agent.WireTurnCredentials(func(contract.CredentialRequest) (contract.LeasedCredential, error) {
		t.Error("a catalog asked for the key")
		return contract.LeasedCredential{}, errors.New("unexpected")
	})
	models := bench.agent.CatalogModelsForAccount(contract.AccountCatalogSpec{
		ToolAccountID: 30, Provider: "google", AccountKey: "google:odea:1", AccessMode: apiv3.AccessModeAPIKey,
		Payer: apiv3.AllowancePayerPaid, CredentialCustody: apiv3.CredentialCustodyOdeaManaged,
	})
	if len(models) != 1 || models[0].ID != "google/gemini-2.5-pro" {
		t.Fatalf("models = %+v", models)
	}
}
