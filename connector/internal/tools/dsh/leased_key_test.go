package dsh

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"odea/connector/internal/contract"
	"odea/connector/internal/tools/turnspine"
	"odea/shared/apiv3"
)

func TestManagedKeyFromLaunchToRevocation(t *testing.T) {
	const first, second = "test-first-value-000", "test-second-value-000"
	agent, _ := newTestAgent(t)
	var journal []string
	var turns []contract.TurnResult
	agent.Journal = func(line string) { journal = append(journal, line) }
	agent.OnTurn(func(result contract.TurnResult) { turns = append(turns, result) })
	agent.Trust = func(string) bool { return true }
	repo := filepath.Join(agent.Home, "repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	var asked []contract.CredentialRequest
	current := contract.LeasedCredential{Secret: contract.NewAccountSecret(first), Fingerprint: "fp-1"}
	var refusal error
	agent.WireTurnCredentials(func(request contract.CredentialRequest) (contract.LeasedCredential, error) {
		asked = append(asked, request)
		return current, refusal
	})
	var launchArgv, launchEnv []string
	start := agent.LaunchFile
	agent.LaunchFile = func(argv []string, folder string, env []string, input, output, errs string) (currentTurn, error) {
		launchArgv, launchEnv = argv, env
		return start(argv, folder, env, input, output, errs)
	}
	session, err := agent.Launch(contract.Launch{
		Folder: repo, Provider: "anthropic", Model: "anthropic/demo", Instruction: "hi", Action: 5, Env: inheritedKeys,
		AccountKey: "anthropic:odea:1", AccountType: "subscription", ToolAccountID: 30,
		AccessMode: apiv3.AccessModeAPIKey, Payer: apiv3.AllowancePayerPaid, CredentialCustody: apiv3.CredentialCustodyOdeaManaged,
	})
	if err != nil {
		t.Fatal(err)
	}
	agent.Mu.Lock()
	conv := agent.Convs[session.SessionKey]
	agent.Mu.Unlock()
	<-conv.FirstDone
	if envValue(launchEnv, "ANTHROPIC_API_KEY") != first || envValue(launchEnv, "GEMINI_API_KEY") != "" || envValue(launchEnv, "ANTHROPIC_AUTH_TOKEN") != "" {
		t.Fatal("the first turn did not get its key alone")
	}
	if strings.Contains(strings.Join(launchArgv, " "), first) {
		t.Fatal("the key is on the command line")
	}
	if len(asked) != 1 || asked[0].Purpose != apiv3.CredentialLeaseLaunch || asked[0].ActionID != 5 || asked[0].Tool != Tool {
		t.Fatalf("asked = %+v", asked)
	}

	agent.Jobs.Wait()
	restarted, _ := newTestAgent(t)
	restarted.FileState, restarted.patchesDir, restarted.homeDir = agent.FileState, agent.patchesDir, agent.homeDir
	restarted.Home, restarted.GitRoot, restarted.WorkRoot, restarted.Trust = agent.Home, agent.GitRoot, agent.WorkRoot, agent.Trust
	restarted.OnTurn(func(result contract.TurnResult) { turns = append(turns, result) })
	restarted.load()
	restarted.WireTurnCredentials(func(request contract.CredentialRequest) (contract.LeasedCredential, error) {
		asked = append(asked, request)
		return current, refusal
	})
	current = contract.LeasedCredential{Secret: contract.NewAccountSecret(second), Fingerprint: "fp-2"}
	batch := []turnspine.Entry{{ID: "m1", Thread: "1", Text: "next"}}
	prep, outcome, ok := restarted.prepareTurn(session.SessionKey, batch)
	if !ok || envValue(prep.Env, "ANTHROPIC_API_KEY") != second {
		t.Fatalf("the replaced key did not reach the next turn: outcome %d", outcome)
	}
	if last := asked[len(asked)-1]; last.Purpose != apiv3.CredentialLeaseWake || last.SessionID != 7 || last.ToolAccountID != 30 {
		t.Fatalf("wake asked %+v", last)
	}

	refusal = contract.NewFailure("API key not received from Odea: timeout")
	if _, outcome, ok = restarted.prepareTurn(session.SessionKey, batch); ok || outcome != turnspine.TurnFailed {
		t.Fatalf("server unreachable = %d, want a retry", outcome)
	}
	refusal = &contract.CredentialRefusal{Reason: "API key unavailable: the provider refuses its key"}
	if _, outcome, ok = restarted.prepareTurn(session.SessionKey, batch); ok || outcome != turnspine.TurnGaveUp {
		t.Fatalf("revoked key = %d, want given up", outcome)
	}
	if last := turns[len(turns)-1]; !last.GaveUp || !last.CredentialRefused {
		t.Fatalf("reported = %+v", last)
	}

	for _, dir := range []string{filepath.Dir(agent.FileState), agent.patchesDir} {
		err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() {
				return err
			}
			raw, err := os.ReadFile(path)
			if strings.Contains(string(raw), first) || strings.Contains(string(raw), second) {
				t.Errorf("key written to %s", path)
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if text := strings.Join(journal, "\n"); strings.Contains(text, first) || strings.Contains(text, second) {
		t.Fatal("key in the journal")
	}
}

func TestManagedLaunchRefusedBeforeAnySession(t *testing.T) {
	agent, _ := newTestAgent(t)
	agent.Trust = func(string) bool { return true }
	agent.WireDeclaration(func(contract.Signal) (contract.Declared, error) {
		t.Error("a refused launch was declared")
		return contract.Declared{}, errors.New("unexpected")
	})
	repo := filepath.Join(agent.Home, "repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	launch := contract.Launch{
		Folder: repo, Provider: "anthropic", Model: "anthropic/demo", ToolAccountID: 30,
		CredentialCustody: apiv3.CredentialCustodyOdeaManaged, Payer: apiv3.AllowancePayerPaid,
	}
	refusedWith := func(name string) {
		t.Helper()
		_, err := agent.Launch(launch)
		var refusal *contract.Refusal
		if !errors.As(err, &refusal) || refusal.Code != apiv3.CodeAccountCredentialUnavailable {
			t.Errorf("%s = %v", name, err)
		}
	}
	refusedWith("no resolver")
	agent.WireTurnCredentials(func(contract.CredentialRequest) (contract.LeasedCredential, error) {
		return contract.LeasedCredential{Secret: contract.NewAccountSecret("test-value-000"), Fingerprint: "fp"}, nil
	})
	agent.readRoutes = func() map[string]bool { return map[string]bool{"anthropic": true} }
	refusedWith("own credential on the machine")
}
