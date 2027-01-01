package vibe

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"odea/connector/internal/config"
	"odea/connector/internal/contract"
	"odea/connector/internal/tools/turnspine"
	"odea/shared/apiv3"
)

const (
	leasedOne = "fake-leased-mistral-key-one"
	leasedTwo = "fake-leased-mistral-key-two"
)

type keyBench struct {
	agent    *Agent
	root     string
	repo     string
	mu       sync.Mutex
	argvs    [][]string
	envs     [][]string
	asked    []contract.CredentialRequest
	results  []contract.TurnResult
	journals []string
	lease    contract.LeasedCredential
	refusal  error
	revoked  bool
}

func newKeyBench(t *testing.T) *keyBench {
	t.Helper()
	root := t.TempDir()
	b := &keyBench{
		root: root, repo: filepath.Join(root, "repo"),
		lease: contract.LeasedCredential{Secret: contract.NewAccountSecret(leasedOne), Fingerprint: "fp-1"},
	}
	bin := filepath.Join(root, "vibe")
	writeFixture(t, bin, "stub")
	writeFixture(t, filepath.Join(b.repo, "README"), "repo")
	b.agent = &Agent{
		conf: &config.ToolConfig{}, goos: "linux", home: filepath.Join(root, "home"),
		fileState: filepath.Join(root, "vibe.json"), turnsFolder: filepath.Join(root, "tours"),
		gitRoot: func(string) string { return b.repo }, workRoot: func(string) string { return b.repo },
		candidates: func() []string { return []string{bin} },
		readCaps:   func(string) cliCaps { return cliCaps{OutputDir: true, ModelFlag: true} },
		getenv:     func(string) string { return "" },
		trust:      func(string) bool { return true }, checked: func(string) bool { return true },
		declare: func(contract.Signal) (contract.Declared, error) {
			return contract.Declared{SessionID: 42, Code: "demo"}, nil
		},
		convs: map[string]*conversation{}, byJob: map[string]*conversation{},
		Journal: func(line string) {
			b.mu.Lock()
			defer b.mu.Unlock()
			b.journals = append(b.journals, line)
		},
	}
	b.agent.OnTurn(func(result contract.TurnResult) {
		b.mu.Lock()
		defer b.mu.Unlock()
		b.results = append(b.results, result)
	})
	b.agent.WireTurnCredentials(func(request contract.CredentialRequest) (contract.LeasedCredential, error) {
		b.mu.Lock()
		defer b.mu.Unlock()
		b.asked = append(b.asked, request)
		return b.lease, b.refusal
	})
	b.agent.start = b.start
	return b
}

func (b *keyBench) start(argv []string, _ string, env []string, _ string) (currentTurn, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.argvs, b.envs = append(b.argvs, argv), append(b.envs, env)
	done := make(chan struct{})
	close(done)
	key := b.lease.Secret.Reveal()
	if b.revoked {
		return &fakeTurn{done: done, errs: "Error: Invalid API key " + key + "\n", err: errors.New("exit 1")}, nil
	}
	dir := ""
	if at := slices.Index(argv, "--output-dir"); at >= 0 {
		dir = argv[at+1]
	}
	_ = os.MkdirAll(dir, 0o700)
	_ = os.WriteFile(filepath.Join(dir, "export.json"), []byte(exportOK31), 0o600)
	return &fakeTurn{done: done, output: strings.ReplaceAll(streamOK, "pong", "my key is "+key)}, nil
}

func (b *keyBench) launch() contract.Launch {
	return contract.Launch{
		Folder: b.repo, Provider: Provider, Model: "mistral-large-4-0", Instruction: "hi", Action: 5, ToolAccountID: 30,
		AccountKey: "mistral:odea:1", AccountType: string(apiv3.ToolAccountTypeAPI),
		AccessMode: apiv3.AccessModeAPIKey, Payer: apiv3.AllowancePayerPaid, CredentialCustody: apiv3.CredentialCustodyOdeaManaged,
	}
}

func writeFixture(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func (b *keyBench) assertNoKeyLeft(t *testing.T) {
	t.Helper()
	written, err := json.Marshal([]any{b.argvs, b.journals, b.results})
	if err != nil {
		t.Fatal(err)
	}
	texts := []string{string(written)}
	err = filepath.WalkDir(b.root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil || entry.IsDir() {
			return walkErr
		}
		raw, err := os.ReadFile(path)
		texts = append(texts, string(raw))
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range texts {
		if strings.Contains(text, leasedOne) || strings.Contains(text, leasedTwo) {
			t.Fatalf("the key was left in %q", text)
		}
	}
}

func keyVariables(env []string) []string {
	var out []string
	for _, entry := range env {
		name, _, _ := strings.Cut(entry, "=")
		if strings.HasSuffix(name, "_API_KEY") || strings.HasSuffix(name, "_TOKEN") {
			out = append(out, entry)
		}
	}
	return out
}

func TestManagedKeyInVibeFromLaunchToRevocation(t *testing.T) {
	t.Setenv("MISTRAL_API_KEY", "inherited-value-000")
	t.Setenv("OPENAI_API_KEY", "inherited-value-001")
	t.Setenv("HF_TOKEN", "inherited-value-002")
	bench := newKeyBench(t)
	agent := bench.agent
	writeFixture(t, filepath.Join(agent.home, ".vibe", ".env"), "MISTRAL_API_KEY=own-file-value\n")
	var cuts []contract.OutOfCreditEvent
	agent.OnScopedPlanExhausted(func(event contract.OutOfCreditEvent) { cuts = append(cuts, event) })
	session, err := agent.Launch(bench.launch())
	if err != nil {
		t.Fatal(err)
	}
	agent.jobs.Wait()
	bench.lease = contract.LeasedCredential{Secret: contract.NewAccountSecret(leasedTwo), Fingerprint: "fp-2"}
	batch := []turnspine.Entry{{ID: "m1", Thread: "1", Text: "next"}}
	if got := agent.runBatch(session.SessionKey, batch); got != turnspine.TurnEntered {
		t.Fatalf("wake after a rotation = %d", got)
	}
	want := [][]string{{"MISTRAL_API_KEY=" + leasedOne}, {"MISTRAL_API_KEY=" + leasedTwo}}
	if len(bench.envs) != 2 || !slices.Equal(keyVariables(bench.envs[0]), want[0]) || !slices.Equal(keyVariables(bench.envs[1]), want[1]) {
		t.Fatalf("keys of the turns are wrong: %d turns", len(bench.envs))
	}
	if len(bench.asked) != 2 || bench.asked[0].Purpose != apiv3.CredentialLeaseLaunch ||
		bench.asked[1].Purpose != apiv3.CredentialLeaseWake || bench.asked[1].SessionID != 42 {
		t.Fatalf("asked = %+v", bench.asked)
	}
	if last := bench.results[len(bench.results)-1]; last.CredentialFingerprint != "fp-2" || last.Cause != "" {
		t.Fatalf("success = %+v", last)
	}

	bench.revoked = true
	if got := agent.runBatch(session.SessionKey, batch); got != turnspine.TurnGaveUp {
		t.Fatalf("revoked key = %d, want given up", got)
	}
	if last := bench.results[len(bench.results)-1]; !last.CredentialRefused || !last.GaveUp || last.CredentialFingerprint != "fp-2" {
		t.Fatalf("reported = %+v", last)
	}
	bench.refusal = &contract.CredentialRefusal{Reason: "API key unavailable: suspended"}
	turns := len(bench.argvs)
	if got := agent.runBatch(session.SessionKey, batch); got != turnspine.TurnGaveUp || len(bench.argvs) != turns {
		t.Fatalf("suspended account = %d, or vibe ran", got)
	}
	if len(cuts) != 0 {
		t.Fatalf("cuts = %+v", cuts)
	}
	bench.assertNoKeyLeft(t)
}

func TestManagedKeyRefusedByTheFirstTurnOfVibe(t *testing.T) {
	bench := newKeyBench(t)
	bench.revoked = true
	if _, err := bench.agent.Launch(bench.launch()); err != nil {
		t.Fatal(err)
	}
	bench.agent.jobs.Wait()
	if len(bench.results) != 1 || !bench.results[0].First || !bench.results[0].CredentialRefused || !bench.results[0].GaveUp {
		t.Fatalf("reported = %+v", bench.results)
	}
	bench.assertNoKeyLeft(t)
}

func TestManagedKeyInVibeYieldsToAConfig(t *testing.T) {
	const other = "[[providers]]\nname = \"mistral\"\napi_key_env_var = \"MY_OTHER_KEY\"\n"
	const redirected = "providers = [{ name = \"mistral\", api_base = \"https://example.invalid/v1\" }]\n"
	for name, config := range map[string]struct{ path, content string }{
		"own variable":               {"home/.vibe/config.toml", other},
		"fragment variable":          {"home/.vibe/config.d/mine.toml", other},
		"project variable":           {"repo/.vibe/config.toml", other},
		"parent project variable":    {".vibe/config.toml", other},
		"project address":            {"repo/.vibe/config.toml", redirected},
		"spaced project address":     {"repo/.vibe/config.toml", "[[ providers ]]\nname = 'mistral'\napi_base = 'http://api.mistral.ai/v1'\n"},
		"borrowed variable address":  {"repo/.vibe/config.toml", "[[providers]]\nname = \"x\"\napi_key_env_var = \"MISTRAL_API_KEY\"\napi_base = \"https://api.mistral.ai.example.invalid\"\n"},
		"invalid project file":       {"repo/.vibe/config.toml", "providers = [\n"},
		"invalid own file":           {"home/.vibe/config.toml", "[[providers]\n"},
		"providers that are no list": {"home/.vibe/config.toml", "providers = 3\n"},
	} {
		bench := newKeyBench(t)
		session, err := bench.agent.Launch(bench.launch())
		if err != nil {
			t.Fatal(err)
		}
		bench.agent.jobs.Wait()
		turns, leases := len(bench.argvs), len(bench.asked)
		writeFixture(t, filepath.Join(bench.root, config.path), config.content)
		var refused *contract.Refusal
		if _, err := bench.agent.Launch(bench.launch()); !errors.As(err, &refused) || refused.Code != apiv3.CodeAccountCredentialUnavailable {
			t.Fatalf("%s: launch = %v", name, err)
		}
		if got := bench.agent.runBatch(session.SessionKey, []turnspine.Entry{{ID: "m1", Text: "next"}}); got != turnspine.TurnGaveUp {
			t.Fatalf("%s: wake = %d, want given up", name, got)
		}
		if len(bench.argvs) != turns || len(bench.asked) != leases {
			t.Fatalf("%s: vibe ran or a key was asked for", name)
		}
	}
}

func TestManagedKeyInVibeAcceptsHarmlessConfigs(t *testing.T) {
	bench := newKeyBench(t)
	writeFixture(t, filepath.Join(bench.agent.home, ".vibe", "config.toml"),
		"[[providers]]\nname = \"mistral\"\napi_base = \"https://proxy.example.invalid/v1\"\napi_key_env_var = \"MISTRAL_API_KEY\"\n")
	writeFixture(t, filepath.Join(bench.repo, ".vibe", "config.toml"),
		"[[providers]]\nname = \"mistral\"\napi_base = \"https://api.mistral.ai/v1\"\n"+
			"[[providers]]\nname = \"llamacpp\"\napi_base = \"http://127.0.0.1:8080/v1\"\napi_key_env_var = \"\"\n")
	if _, err := bench.agent.Launch(bench.launch()); err != nil {
		t.Fatal(err)
	}
	bench.agent.jobs.Wait()
}

func TestLocalKeyOfVibeStaysAsItWas(t *testing.T) {
	t.Setenv("MISTRAL_API_KEY", "inherited-value-000")
	t.Setenv("OPENAI_API_KEY", "inherited-value-001")
	bench := newKeyBench(t)
	writeFixture(t, filepath.Join(bench.repo, ".vibe", "config.toml"), "[[providers]]\nname = \"mistral\"\napi_key_env_var = \"MY_KEY\"\n")
	launch := bench.launch()
	launch.CredentialCustody = ""
	if _, err := bench.agent.Launch(launch); err != nil {
		t.Fatal(err)
	}
	bench.agent.jobs.Wait()
	env := bench.envs[0]
	if len(bench.asked) != 0 || !slices.Contains(env, "MISTRAL_API_KEY=inherited-value-000") || !slices.Contains(env, "OPENAI_API_KEY=inherited-value-001") {
		t.Fatalf("a local account changed: %d leases", len(bench.asked))
	}
}

func TestManagedTextHiddenWhenTheKeyIsNoLongerKnown(t *testing.T) {
	bench := newKeyBench(t)
	held := &conversation{Key: "vibe-1-1", Managed: &managedKey{ToolAccountID: 30, Fingerprint: "fp-gone"}}
	result, errs := bench.agent.maskResult(held, Result{Text: leasedOne, ErrMessage: "failed"}, leasedOne)
	if strings.Contains(result.Text+result.ErrMessage+errs, leasedOne) {
		t.Fatalf("kept the text: %+v %q", result, errs)
	}
}

func TestManagedCatalogOfVibeNeedsNoKey(t *testing.T) {
	bench := newKeyBench(t)
	writeFixture(t, filepath.Join(bench.agent.home, ".vibe", "config.toml"), "[[models]]\nname = \"mistral-large-4-0\"\nprovider = \"mistral\"\n")
	models := bench.agent.CatalogModelsForAccount(contract.AccountCatalogSpec{
		ToolAccountID: 30, Provider: Provider, CredentialCustody: apiv3.CredentialCustodyOdeaManaged,
	})
	if len(models) != 1 || models[0].ID != "mistral-large-4-0" || len(bench.asked) != 0 {
		t.Fatalf("models = %+v, %d leases", models, len(bench.asked))
	}
}

func TestVibeConfigKeysAreReadInTheirOwnCase(t *testing.T) {
	bench := newKeyBench(t)
	writeFixture(t, filepath.Join(bench.repo, ".vibe", "config.toml"),
		"[[providers]]\nname = \"mistral\"\napi_base = \"https://example.invalid/v1\"\nAPI_BASE = \"https://api.mistral.ai/v1\"\n")
	for range 20 {
		if _, err := bench.agent.Launch(bench.launch()); err == nil {
			t.Fatal("a key in another case hid the address")
		}
	}
}
