package dsh

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"odea/connector/internal/config"
	"odea/connector/internal/contract"
	"odea/connector/internal/tools/turnspine"
	"odea/shared/apiv3"
)

var managedKeys = map[string]string{
	"anthropic:api:1":         "test-anthropic-value",
	"google:api:1":            "test-google-value",
	"deepseek-official:api:1": "test-deepseek-value",
}

var inheritedKeys = map[string]string{
	"ANTHROPIC_API_KEY":            "inherited",
	"ANTHROPIC_AUTH_TOKEN":         "inherited",
	"ANTHROPIC_OAUTH_TOKEN":        "inherited",
	"GEMINI_API_KEY":               "inherited",
	"GOOGLE_API_KEY":               "inherited",
	"GOOGLE_GENERATIVE_AI_API_KEY": "inherited",
	"DEEPSEEK_API_KEY":             "inherited",
}

func wireTestSecrets(agent *Agent) {
	agent.WireAccountSecrets(
		func(provider, accountKey string) (contract.AccountSecret, error) {
			value := managedKeys[accountKey]
			if value == "" || !strings.HasPrefix(accountKey, provider+":") {
				return contract.AccountSecret{}, &contract.AccountSecretError{
					Code: contract.SecretUnknownAccount, Reason: "authentication required: unknown account",
				}
			}
			return contract.NewAccountSecret(value), nil
		},
		func(provider string) bool { return provider == "anthropic" || provider == "google" },
	)
}

func TestSessionEnvStripsManagedKeysFromOtherTurns(t *testing.T) {
	t.Parallel()
	agent, _ := newTestAgent(t)
	wireTestSecrets(agent)
	env, err := agent.sessionEnv(inheritedKeys, "", "openrouter", "", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "GEMINI_API_KEY", "GOOGLE_API_KEY"} {
		if got := envValue(env, name); got != "" {
			t.Errorf("%s reached a non-API turn", name)
		}
	}
	if envValue(env, "DEEPSEEK_API_KEY") != "inherited" {
		t.Error("an unmanaged key must be left alone")
	}
}

func TestSessionEnvInjectsOnlyTheRequestedKey(t *testing.T) {
	t.Parallel()
	agent, _ := newTestAgent(t)
	wireTestSecrets(agent)
	for provider, wantVar := range map[string]string{
		"anthropic": "ANTHROPIC_API_KEY", "google": "GEMINI_API_KEY", "deepseek-official": "DEEPSEEK_API_KEY",
	} {
		env, err := agent.sessionEnv(inheritedKeys, "", provider, provider+":api:1", "api")
		if err != nil {
			t.Fatalf("%s: %v", provider, err)
		}
		for name := range inheritedKeys {
			want := ""
			if name == wantVar {
				want = managedKeys[provider+":api:1"]
			}
			if got := envValue(env, name); got != want {
				t.Errorf("%s: %s = %q, want %q", provider, name, got, want)
			}
		}
	}
}

func TestAPILaunchRefusesAndLaunchesNothing(t *testing.T) {
	t.Parallel()
	for name, launch := range map[string]contract.Launch{
		"missing account key":     {Provider: "anthropic", Model: "anthropic/demo"},
		"unknown account key":     {Provider: "anthropic", Model: "anthropic/demo", AccountKey: "anthropic:api:9"},
		"provider without an env": {Provider: "unmapped", Model: "unmapped/demo", AccountKey: "anthropic:api:1"},
		"no provider":             {AccountKey: "anthropic:api:1"},
		"local":                   {Provider: "local", Model: "ep0/demo", AccountKey: "anthropic:api:1"},
	} {
		agent, _ := newTestAgent(t)
		wireTestSecrets(agent)
		agent.WireDeclaration(func(contract.Signal) (contract.Declared, error) {
			t.Errorf("%s: a refused launch was declared", name)
			return contract.Declared{}, errors.New("unexpected")
		})
		agent.LaunchFile = func([]string, string, []string, string, string, string) (currentTurn, error) {
			t.Errorf("%s: a refused launch started dsh", name)
			return nil, errors.New("unexpected")
		}
		repo := filepath.Join(agent.Home, "repo")
		if err := os.MkdirAll(repo, 0o755); err != nil {
			t.Fatal(err)
		}
		agent.Trust = func(string) bool { return true }
		agent.versionOf = func(string, []string) string { return "0.3.0-rc.3" }
		launch.Folder, launch.AccountType, launch.Instruction = repo, "api", "hi"
		_, err := agent.Launch(launch)
		if err == nil || !strings.Contains(err.Error(), "authentication required") {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}

func TestAPILaunchAndNextTurnKeepTheKeyOffDisk(t *testing.T) {
	t.Parallel()
	agent, _ := newTestAgent(t)
	wireTestSecrets(agent)
	var journal []string
	agent.Journal = func(line string) { journal = append(journal, line) }
	agent.versionOf = func(string, []string) string { return "0.3.0-rc.3" }
	agent.Trust = func(string) bool { return true }
	agent.WireDeclaration(func(contract.Signal) (contract.Declared, error) {
		return contract.Declared{SessionID: 7}, nil
	})
	repo := filepath.Join(agent.Home, "repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	var launchEnv []string
	start := agent.LaunchFile
	agent.LaunchFile = func(argv []string, folder string, env []string, input, output, errs string) (currentTurn, error) {
		launchEnv = env
		return start(argv, folder, env, input, output, errs)
	}
	session, err := agent.Launch(contract.Launch{
		Folder: repo, Model: "anthropic/demo", Instruction: "hi",
		AccountKey: "anthropic:api:1", AccountType: "api",
	})
	if err != nil {
		t.Fatal(err)
	}
	agent.Mu.Lock()
	conv := agent.Convs[session.SessionKey]
	agent.Mu.Unlock()
	<-conv.FirstDone
	secret := managedKeys["anthropic:api:1"]
	if envValue(launchEnv, "ANTHROPIC_API_KEY") != secret {
		t.Fatal("first turn without its key")
	}

	restarted, _ := newTestAgent(t)
	restarted.FileState, restarted.patchesDir, restarted.homeDir = agent.FileState, agent.patchesDir, agent.homeDir
	restarted.Home, restarted.GitRoot, restarted.WorkRoot = agent.Home, agent.GitRoot, agent.WorkRoot
	restarted.Trust, restarted.versionOf = agent.Trust, agent.versionOf
	restarted.load()
	wireTestSecrets(restarted)
	prep, outcome, ok := restarted.prepareTurn(session.SessionKey, []turnspine.Entry{{ID: "m1", Thread: "1", Text: "next"}})
	if !ok || envValue(prep.Env, "ANTHROPIC_API_KEY") != secret {
		t.Fatalf("next turn without its key: outcome %d", outcome)
	}

	facts := restarted.collectFacts(restarted.Convs[session.SessionKey],
		`{"type":"error","message":"bad key `+secret+`"}`, "rejected "+secret)
	if strings.Contains(facts.ErrMessage+facts.Stderr, secret) {
		t.Fatal("key echoed by dsh not masked")
	}
	for _, dir := range []string{filepath.Dir(agent.FileState), agent.patchesDir} {
		err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() {
				return err
			}
			raw, err := os.ReadFile(path)
			if strings.Contains(string(raw), secret) {
				t.Errorf("key written to %s", path)
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if strings.Contains(strings.Join(journal, "\n"), secret) {
		t.Fatal("key in the journal")
	}

	restarted.WireAccountSecrets(nil, nil)
	if _, _, ok := restarted.prepareTurn(session.SessionKey, []turnspine.Entry{{ID: "m2"}}); ok {
		t.Fatal("a turn without its key must be refused")
	}
}

func TestCatalogModelsForAPIAccount(t *testing.T) {
	t.Parallel()
	agent, _ := newTestAgent(t)
	wireTestSecrets(agent)
	agent.Conf = &config.ToolConfig{Models: []config.ModelConfig{{ID: "anthropic/demo", Label: "Demo"}}}
	apiType := string(apiv3.ToolAccountTypeAPI)
	if got := agent.CatalogModelsForAccount(contract.AccountCatalogSpec{
		Provider: "anthropic", AccountKey: "anthropic:api:1", AccountType: apiType, Payer: apiv3.AllowancePayerPaid,
	}); len(got) != 1 {
		t.Fatalf("api account catalog = %+v", got)
	}
	if got := agent.CatalogModelsForAccount(contract.AccountCatalogSpec{
		Provider: "anthropic", AccountKey: "anthropic:api:9", AccountType: apiType, Payer: apiv3.AllowancePayerPaid,
	}); got != nil {
		t.Fatalf("unknown account key must list nothing: %+v", got)
	}
}
