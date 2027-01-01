package grok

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
	"time"

	"odea/connector/internal/contract"
	"odea/connector/internal/testhome"
	"odea/connector/internal/tools/turnspine"
	"odea/shared/apiv3"
)

const (
	leasedOne = "fake-leased-xai-key-one"
	leasedTwo = "fake-leased-xai-key-two"
)

var testModTime = time.Unix(1_900_000_000, 0)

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
	testhome.Set(t, filepath.Join(root, "home"))
	t.Setenv("GROK_HOME", "")
	writeHardenedConfig(t, filepath.Join(root, "home"))
	b := &keyBench{
		root: root, repo: filepath.Join(root, "repo"),
		lease: contract.LeasedCredential{Secret: contract.NewAccountSecret(leasedOne), Fingerprint: "fp-1"},
	}
	bin := filepath.Join(root, "grok")
	writeFileAt(t, bin, "stub", testModTime)
	if err := os.MkdirAll(b.repo, 0o700); err != nil {
		t.Fatal(err)
	}
	agent := newTestAgent()
	agent.Home = filepath.Join(root, "home")
	agent.FileState = filepath.Join(root, "grok.json")
	agent.TurnsFolder = filepath.Join(root, "tours")
	agent.Candidates = func() []string { return []string{bin} }
	agent.GitRoot = func(string) string { return b.repo }
	agent.WorkRoot = func(string) string { return b.repo }
	agent.Trust = func(string) bool { return true }
	agent.Checked = func(string) bool { return true }
	agent.readModels = func(string) (string, error) { return "", errors.New("not signed in") }
	agent.Declare = func(contract.Signal) (contract.Declared, error) {
		return contract.Declared{SessionID: 42, Code: "demo"}, nil
	}
	agent.Journal = func(line string) {
		b.mu.Lock()
		defer b.mu.Unlock()
		b.journals = append(b.journals, line)
	}
	agent.OnTurn(func(result contract.TurnResult) {
		b.mu.Lock()
		defer b.mu.Unlock()
		b.results = append(b.results, result)
	})
	agent.WireTurnCredentials(func(request contract.CredentialRequest) (contract.LeasedCredential, error) {
		b.mu.Lock()
		defer b.mu.Unlock()
		b.asked = append(b.asked, request)
		return b.lease, b.refusal
	})
	agent.Start = b.start
	b.agent = agent
	return b
}

func (b *keyBench) start(argv []string, _ string, env []string, _ string) (turnspine.Turn, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.argvs, b.envs = append(b.argvs, argv), append(b.envs, env)
	key := b.lease.Secret.Reveal()
	if b.revoked {
		output := `{"type":"error","message":"Invalid API key ` + key + `","statusCode":401}` + "\n"
		return newFakeTurn(output, "refused "+key, errors.New("exit 1")), nil
	}
	return newFakeTurn(strings.Replace(streamOK, `"ng"`, `"ng `+key+`"`, 1), "", nil), nil
}

func (b *keyBench) launch() contract.Launch {
	return contract.Launch{
		Folder: b.repo, Provider: Provider, Model: "grok-build", Instruction: "hi", Action: 5, ToolAccountID: 30,
		AccountKey: "xai:odea:1", AccountType: string(apiv3.ToolAccountTypeAPI),
		AccessMode: apiv3.AccessModeAPIKey, Payer: apiv3.AllowancePayerPaid, CredentialCustody: apiv3.CredentialCustodyOdeaManaged,
	}
}

func (b *keyBench) spawn(t *testing.T) string {
	t.Helper()
	session, err := b.agent.Launch(b.launch())
	if err != nil {
		t.Fatal(err)
	}
	b.agent.Jobs.Wait()
	return session.SessionKey
}

func (b *keyBench) wake(key string) turnspine.BatchResult {
	return turnspine.RunBatch(&b.agent.Core, key, []turnspine.Entry{{ID: "m1", Thread: "1", Text: "next"}})
}

func (b *keyBench) assertNoKeyLeft(t *testing.T) {
	t.Helper()
	b.mu.Lock()
	defer b.mu.Unlock()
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

func leasedEnv(key string) []string {
	return []string{"XAI_API_KEY=" + key, "GROK_CODE_XAI_API_KEY=" + key}
}

func TestManagedKeyInGrokFromLaunchToRevocation(t *testing.T) {
	t.Setenv("XAI_API_KEY", "inherited-value-000")
	t.Setenv("OPENAI_API_KEY", "inherited-value-001")
	t.Setenv("HF_TOKEN", "inherited-value-002")
	bench := newKeyBench(t)
	var cuts []contract.OutOfCreditEvent
	bench.agent.OnScopedPlanExhausted(func(event contract.OutOfCreditEvent) { cuts = append(cuts, event) })
	key := bench.spawn(t)
	bench.lease = contract.LeasedCredential{Secret: contract.NewAccountSecret(leasedTwo), Fingerprint: "fp-2"}
	if got := bench.wake(key); got.Outcome != turnspine.TurnEntered {
		t.Fatalf("wake after a rotation = %+v", got)
	}
	if len(bench.envs) != 2 || !slices.Equal(keyVariables(bench.envs[0]), leasedEnv(leasedOne)) ||
		!slices.Equal(keyVariables(bench.envs[1]), leasedEnv(leasedTwo)) {
		t.Fatalf("keys of the turns are wrong: %d turns", len(bench.envs))
	}
	if len(bench.asked) != 2 || bench.asked[0].Purpose != apiv3.CredentialLeaseLaunch ||
		bench.asked[1].Purpose != apiv3.CredentialLeaseWake || bench.asked[1].SessionID != 42 {
		t.Fatalf("asked = %+v", bench.asked)
	}

	bench.revoked = true
	if got := bench.wake(key); got.Outcome != turnspine.TurnGaveUp {
		t.Fatalf("revoked key = %+v, want given up", got)
	}
	if last := bench.results[len(bench.results)-1]; !last.CredentialRefused || !last.GaveUp || last.CredentialFingerprint != "fp-2" {
		t.Fatalf("reported = %+v", last)
	}
	bench.refusal = &contract.CredentialRefusal{Reason: "API key unavailable: suspended"}
	turns := len(bench.argvs)
	if got := bench.wake(key); got.Outcome != turnspine.TurnGaveUp || len(bench.argvs) != turns {
		t.Fatalf("suspended account = %+v, or grok ran", got)
	}
	bench.assertNoKeyLeft(t)
}

func TestManagedKeyInGrokYieldsToItsOwnSignIn(t *testing.T) {
	bench := newKeyBench(t)
	key := bench.spawn(t)
	turns, leases := len(bench.argvs), len(bench.asked)
	signIn := filepath.Join(bench.agent.Home, ".grok", "auth.json")
	writeFileAt(t, signIn, `{"issuer::id":{"key":"own-sign-in"}}`, testModTime)
	var refused *contract.Refusal
	if _, err := bench.agent.Launch(bench.launch()); !errors.As(err, &refused) || refused.Code != apiv3.CodeAccountCredentialUnavailable {
		t.Fatalf("launch over grok's own sign-in = %v", err)
	}
	if got := bench.wake(key); got.Outcome != turnspine.TurnGaveUp {
		t.Fatalf("wake over grok's own sign-in = %+v", got)
	}
	if len(bench.argvs) != turns || len(bench.asked) != leases {
		t.Fatal("grok ran or a key was asked for")
	}
	for content, want := range map[string]bool{`{}`: false, ``: true, `not json`: true, `{"token":"x"}`: true} {
		writeFileAt(t, signIn, content, testModTime)
		if got := keepsOwnSignIn(signIn); got != want {
			t.Errorf("%q = %v", content, got)
		}
	}
}

func TestManagedKeyInGrokYieldsToItsConfig(t *testing.T) {
	for name, added := range map[string]string{
		"model key":       "\n[model.mine]\napi_key = \"fake\"\n",
		"model variable":  "\n[model.mine]\nenv_key = \"MY_OTHER_KEY\"\n",
		"model provider":  "\n[auth_provider.mine]\ncommand = \"print-token\"\n[model.mine]\nauth_provider = \"mine\"\n",
		"inline model":    "\n[model]\nmine = { env_key = [\"MY_OTHER_KEY\"] }\n",
		"command":         "\n[auth]\nauth_provider_command = \"print-token\"\n",
		"environment":     "",
		"invalid content": "\n[model\n",
	} {
		bench := newKeyBench(t)
		key := bench.spawn(t)
		turns, leases := len(bench.argvs), len(bench.asked)
		path := filepath.Join(bench.agent.Home, ".grok", "config.toml")
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		writeFileAt(t, path, string(raw)+added, testModTime)
		if added == "" {
			t.Setenv("GROK_AUTH_PROVIDER_COMMAND", "print-token")
		}
		var refused *contract.Refusal
		if _, err := bench.agent.Launch(bench.launch()); !errors.As(err, &refused) {
			t.Fatalf("%s: launch = %v", name, err)
		}
		if got := bench.wake(key); got.Outcome != turnspine.TurnGaveUp {
			t.Fatalf("%s: wake = %+v", name, got)
		}
		if len(bench.argvs) != turns || len(bench.asked) != leases {
			t.Fatalf("%s: grok ran or a key was asked for", name)
		}
		t.Setenv("GROK_AUTH_PROVIDER_COMMAND", "")
	}
}

func TestLocalKeyOfGrokStaysAsItWas(t *testing.T) {
	t.Setenv("XAI_API_KEY", "inherited-value-000")
	t.Setenv("OPENAI_API_KEY", "inherited-value-001")
	bench := newKeyBench(t)
	writeFileAt(t, filepath.Join(bench.agent.Home, ".grok", "auth.json"), `{"token":"own"}`, testModTime)
	launch := bench.launch()
	launch.CredentialCustody = ""
	if _, err := bench.agent.Launch(launch); err != nil {
		t.Fatal(err)
	}
	bench.agent.Jobs.Wait()
	env := bench.envs[0]
	if len(bench.asked) != 0 || !slices.Contains(env, "XAI_API_KEY=inherited-value-000") || !slices.Contains(env, "OPENAI_API_KEY=inherited-value-001") {
		t.Fatalf("a local account changed: %d leases", len(bench.asked))
	}
}

func TestManagedCatalogOfGrokNeedsNoKey(t *testing.T) {
	bench := newKeyBench(t)
	models := bench.agent.CatalogModelsForAccount(contract.AccountCatalogSpec{
		ToolAccountID: 30, Provider: Provider, CredentialCustody: apiv3.CredentialCustodyOdeaManaged,
	})
	if len(models) == 0 || len(bench.asked) != 0 {
		t.Fatalf("models = %+v, %d leases", models, len(bench.asked))
	}
}
