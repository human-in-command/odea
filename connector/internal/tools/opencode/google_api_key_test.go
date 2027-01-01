package opencode

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"odea/connector/internal/config"
	"odea/connector/internal/contract"
	"odea/connector/internal/providers"
	"odea/connector/internal/tools/turnspine"
	"odea/shared/apiv3"
)

const googleAPIVerbose = `google/gemini-2.5-pro
{
  "id": "gemini-2.5-pro",
  "name": "Gemini 2.5 Pro",
  "cost": {"input": 1.25, "output": 10.0},
  "limit": {"context": 1000000},
  "capabilities": {"toolcall": true}
}
google/gemini-2.5-flash
{
  "id": "gemini-2.5-flash",
  "name": "Gemini 2.5 Flash",
  "cost": {"input": 0.15, "output": 0.6},
  "limit": {"context": 1000000},
  "capabilities": {"toolcall": true}
}
`

type recordedOpenCodeInvocation struct {
	argv     []string
	folder   string
	env      []string
	model    string
	session  string
	hasKey   bool
	keyValue string
}

type fakeOpenCodeRuntime struct {
	mu          sync.Mutex
	invocations []recordedOpenCodeInvocation
	journals    []string
	turns       []contract.TurnResult
	credits     []contract.OutOfCreditEvent
	afterTurns  int
	mode        string
	nextTurn    func(inv recordedOpenCodeInvocation) (string, string, error)
	notify      chan struct{}
}

func (f *fakeOpenCodeRuntime) setMode(mode string) {
	f.mu.Lock()
	f.mode = mode
	f.mu.Unlock()
}

func (f *fakeOpenCodeRuntime) getMode() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.mode
}

func (f *fakeOpenCodeRuntime) snapshotJournals() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.journals...)
}

func (f *fakeOpenCodeRuntime) snapshotTurns() []contract.TurnResult {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]contract.TurnResult(nil), f.turns...)
}

func (f *fakeOpenCodeRuntime) snapshotCredits() []contract.OutOfCreditEvent {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]contract.OutOfCreditEvent(nil), f.credits...)
}

func (f *fakeOpenCodeRuntime) afterTurnsCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.afterTurns
}

func signalChan(ch chan struct{}) {
	if ch == nil {
		return
	}
	select {
	case ch <- struct{}{}:
	default:
	}
}

func awaitUntil(t *testing.T, ch <-chan struct{}, label string, cond func() bool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	for !cond() {
		select {
		case <-ch:
		case <-ctx.Done():
			t.Fatalf("timed out waiting for %s", label)
		}
	}
}

func envLookup(env []string, name string) (string, bool) {
	prefix := name + "="
	for _, entry := range env {
		if strings.HasPrefix(entry, prefix) {
			return strings.TrimPrefix(entry, prefix), true
		}
	}
	return "", false
}

func flagValue(argv []string, flag string) string {
	for i := 0; i+1 < len(argv); i++ {
		if argv[i] == flag {
			return argv[i+1]
		}
	}
	return ""
}

func writeTestGoogleKeyFile(t *testing.T, dir, name, rawKey string, perm os.FileMode) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(rawKey+"\n"), perm); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		if err := os.Chmod(path, perm); err != nil {
			t.Fatal(err)
		}
	}
	return path
}

func newTestGoogleProvider(t *testing.T, accConf *config.AccountConfig) *providers.Google {
	t.Helper()
	all := providers.All(&config.MachineConfig{
		Accounts: map[string]*config.AccountConfig{"google": accConf},
	}, "")
	for _, provItem := range all {
		if googleProv, ok := provItem.(*providers.Google); ok {
			return googleProv
		}
	}
	t.Fatal("google provider not found in providers.All")
	return nil
}

func findGoogleAPIAccount(t *testing.T, prov *providers.Google) (contract.LocalAccount, string) {
	t.Helper()
	accs, err := prov.MachineAccounts()
	if err != nil {
		t.Fatalf("MachineAccounts err=%v", err)
	}
	for _, acc := range accs {
		if acc.Type == string(apiv3.ToolAccountTypeAPI) {
			return acc, prov.Identifier(acc)
		}
	}
	t.Fatalf("no google api account found in %+v", accs)
	return contract.LocalAccount{}, ""
}

func newGoogleAPITestAgent(
	t *testing.T,
	dir, bin, repo string,
	conf *config.ToolConfig,
	prov *providers.Google,
	runtimeFake *fakeOpenCodeRuntime,
) *Agent {
	t.Helper()
	agent := newTestAgent()
	agent.Conf = conf
	agent.Home = dir
	agent.TurnsFolder = filepath.Join(dir, "turns")
	agent.FileState = filepath.Join(dir, "opencode.json")
	agent.Discarded = discardedEnv
	agent.Trust = func(string) bool { return true }
	agent.Checked = func(string) bool { return true }
	agent.Candidates = func() []string { return []string{bin} }
	agent.OffService = func(cmd []string, _ string) []string { return cmd }
	agent.GitRoot = func(string) string { return repo }
	agent.WorkRoot = func(string) string { return repo }
	agent.Journal = func(line string) {
		runtimeFake.mu.Lock()
		runtimeFake.journals = append(runtimeFake.journals, line)
		runtimeFake.mu.Unlock()
	}
	agent.OnTurn(func(r contract.TurnResult) {
		runtimeFake.mu.Lock()
		runtimeFake.turns = append(runtimeFake.turns, r)
		runtimeFake.mu.Unlock()
		signalChan(runtimeFake.notify)
	})
	agent.OnScopedPlanExhausted(func(ev contract.OutOfCreditEvent) {
		runtimeFake.mu.Lock()
		runtimeFake.credits = append(runtimeFake.credits, ev)
		runtimeFake.mu.Unlock()
		signalChan(runtimeFake.notify)
	})
	agent.AfterTurn = func(*conversation) {
		runtimeFake.mu.Lock()
		runtimeFake.afterTurns++
		runtimeFake.mu.Unlock()
		signalChan(runtimeFake.notify)
	}
	agent.WireAccountSecrets(
		func(provider, accountKey string) (contract.AccountSecret, error) {
			if strings.EqualFold(provider, "google") && prov != nil {
				return prov.ResolveAccountSecret(accountKey)
			}
			return contract.AccountSecret{}, &contract.AccountSecretError{
				Code:   contract.SecretUnknownAccount,
				Reason: "authentication required: unknown provider",
			}
		},
		func(provider string) bool {
			return strings.EqualFold(provider, "google") && prov != nil && prov.HasAPIAccounts()
		},
	)
	agent.Start = func(argv []string, folder string, env []string, input string) (turnspine.Turn, error) {
		val, ok := envLookup(env, "GOOGLE_GENERATIVE_AI_API_KEY")
		inv := recordedOpenCodeInvocation{
			argv:     append([]string(nil), argv...),
			folder:   folder,
			env:      append([]string(nil), env...),
			model:    flagValue(argv, "--model"),
			session:  flagValue(argv, "--session"),
			hasKey:   ok,
			keyValue: val,
		}
		runtimeFake.mu.Lock()
		runtimeFake.invocations = append(runtimeFake.invocations, inv)
		fn := runtimeFake.nextTurn
		notify := runtimeFake.notify
		runtimeFake.mu.Unlock()
		out, errs, err := fn(inv)
		signalChan(notify)
		return &fakeTurn{output: out, errs: errs, err: err, done: closedChan()}, nil
	}
	agent.Load()
	t.Cleanup(func() {
		agent.Jobs.Wait()
	})
	return agent
}

func closedChan() chan struct{} {
	ch := make(chan struct{})
	close(ch)
	return ch
}

func TestGoogleAPIKeyCatalogExposesPaidModelsWithoutBreakingFreeRules(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	bin := filepath.Join(dir, "opencode")
	if err := os.WriteFile(bin, []byte("opencode"), 0o755); err != nil {
		t.Fatal(err)
	}
	repo := filepath.Join(dir, "repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}

	rawKey := "AIza" + "SyOpenCodeUnitCatalogKey00001"
	keyPath := writeTestGoogleKeyFile(t, dir, "google.key", rawKey, 0o600)
	prov := newTestGoogleProvider(t, &config.AccountConfig{KeyFile: keyPath, Label: "Google Paid"})
	apiAcc, accountKey := findGoogleAPIAccount(t, prov)

	var queriedEnvs [][]string
	runtimeFake := &fakeOpenCodeRuntime{}
	agent := newGoogleAPITestAgent(t, dir, bin, repo, &config.ToolConfig{}, prov, runtimeFake)
	if served := apiAcc.ServingTools([]contract.Tool{agent}); !slices.Contains(served, Tool) {
		t.Fatalf("expected the tool to serve the API key, got %v", served)
	}
	agent.readModelsWithEnv = func(_ string, provider string, env []string) (string, error) {
		queriedEnvs = append(queriedEnvs, append([]string(nil), env...))
		switch provider {
		case "google":
			return googleAPIVerbose, nil
		case "openrouter":
			return verbose + routerVerbose, nil
		default:
			return "", nil
		}
	}

	models := agent.CatalogModelsForAccount(contract.AccountCatalogSpec{
		Provider: "google", AccountKey: accountKey, AccountType: string(apiv3.ToolAccountTypeAPI), Payer: apiv3.AllowancePayerPaid,
	})
	if len(models) != 2 {
		t.Fatalf("expected 2 paid Google models, got %+v", models)
	}
	if models[0].ID != "google/gemini-2.5-flash" || models[1].ID != "google/gemini-2.5-pro" {
		t.Fatalf("unexpected Google API models: %+v", models)
	}
	if !ZeroCostModel("google", "google/gemini-2.5-pro") {
		t.Fatal("ZeroCostModel must not block paid Google models")
	}
	if len(queriedEnvs) != 1 {
		t.Fatalf("expected 1 catalog query, got %d", len(queriedEnvs))
	}
	if val, ok := envLookup(queriedEnvs[0], "GOOGLE_GENERATIVE_AI_API_KEY"); !ok || val != rawKey {
		t.Fatalf("expected GOOGLE_GENERATIVE_AI_API_KEY injected into Google API catalog query, got ok=%v", ok)
	}

	if err := ModelAllowedFor("openrouter/anthropic/claude-sonnet-4", true); err == nil {
		t.Fatal("paid openrouter model must still be refused")
	}
	if err := ModelAllowedFor("kilo/anthropic/claude-sonnet-4", true); err == nil {
		t.Fatal("paid kilo model must still be refused")
	}
	if err := ModelAllowedFor("requesty/anthropic/claude-sonnet-4", true); err == nil {
		t.Fatal("non-whitelisted requesty model must still be refused")
	}
}

func TestGoogleAPIKeyNonAPIQueriesAndSiblingSessionsAreIsolated(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "opencode")
	if err := os.WriteFile(bin, []byte("opencode"), 0o755); err != nil {
		t.Fatal(err)
	}
	repo := filepath.Join(dir, "repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}

	ambientLeak := "AIza" + "SyAmbientLeakNeverInject000001"
	t.Setenv("GOOGLE_GENERATIVE_AI_API_KEY", ambientLeak)
	t.Setenv("GEMINI_API_KEY", ambientLeak)
	t.Setenv("GOOGLE_API_KEY", ambientLeak)
	t.Setenv("OPENROUTER_API_KEY", "sk-or-ambient-openrouter")
	t.Setenv("ANTHROPIC_API_KEY", "sk-ant-ambient-anthropic")

	rawKey := "AIza" + "SyBoundGoogleKeyIsolated000002"
	keyPath := writeTestGoogleKeyFile(t, dir, "google.key", rawKey, 0o600)
	prov := newTestGoogleProvider(t, &config.AccountConfig{KeyFile: keyPath})
	_, accountKey := findGoogleAPIAccount(t, prov)

	var nonAPIQueryEnv []string
	runtimeFake := &fakeOpenCodeRuntime{
		notify: make(chan struct{}, 16),
		nextTurn: func(inv recordedOpenCodeInvocation) (string, string, error) {
			return `{"type":"step_start","sessionID":"ses_sibling12345"}` + "\n" +
				`{"type":"text","sessionID":"ses_sibling12345","part":{"text":"ok"}}` + "\n" +
				`{"type":"step_finish","sessionID":"ses_sibling12345","part":{"reason":"stop","tokens":{"total":10,"input":5,"output":5}}}`, "", nil
		},
	}
	conf := &config.ToolConfig{Env: map[string]string{"GOOGLE_GENERATIVE_AI_API_KEY": ambientLeak}}
	agent := newGoogleAPITestAgent(t, dir, bin, repo, conf, prov, runtimeFake)
	agent.readModelsWithEnv = func(_ string, provider string, env []string) (string, error) {
		nonAPIQueryEnv = append([]string(nil), env...)
		return verbose + routerVerbose, nil
	}

	orModels := agent.CatalogModelsFor("openrouter")
	if len(orModels) == 0 {
		t.Fatal("expected openrouter models")
	}
	if _, ok := envLookup(nonAPIQueryEnv, "GOOGLE_GENERATIVE_AI_API_KEY"); ok {
		t.Fatal("ambient GOOGLE_GENERATIVE_AI_API_KEY leaked into non-API catalog query")
	}
	if _, ok := envLookup(nonAPIQueryEnv, "GEMINI_API_KEY"); ok {
		t.Fatal("ambient GEMINI_API_KEY leaked into non-API catalog query")
	}
	if _, ok := envLookup(nonAPIQueryEnv, "GOOGLE_API_KEY"); ok {
		t.Fatal("ambient GOOGLE_API_KEY leaked into non-API catalog query")
	}
	if val, ok := envLookup(nonAPIQueryEnv, "OPENROUTER_API_KEY"); !ok || val != "sk-or-ambient-openrouter" {
		t.Fatalf("non-API catalog query should preserve OPENROUTER_API_KEY, got ok=%v", ok)
	}

	var sid int64 = 100
	agent.Declare = func(sig contract.Signal) (contract.Declared, error) {
		sid++
		return contract.Declared{SessionID: sid, Code: "code"}, nil
	}

	sib, err := agent.Launch(contract.Launch{
		Folder:   repo,
		Provider: "openrouter",
		Model:    FreeRouter,
		Role:     "worker",
	})
	if err != nil {
		t.Fatalf("sibling Launch failed: %v", err)
	}
	t.Cleanup(func() {
		_, _ = agent.Terminate(contract.TerminateTarget{Job: sib.Job})
	})
	apiSess, err := agent.Launch(contract.Launch{
		Folder:      repo,
		Provider:    "google",
		Model:       "google/gemini-2.5-pro",
		AccountKey:  accountKey,
		AccountType: string(apiv3.ToolAccountTypeAPI),
		Role:        "worker",
	})
	if err != nil {
		t.Fatalf("API Launch failed: %v", err)
	}
	t.Cleanup(func() {
		_, _ = agent.Terminate(contract.TerminateTarget{Job: apiSess.Job})
	})

	awaitUntil(t, runtimeFake.notify, "2 sibling/API invocations", func() bool {
		runtimeFake.mu.Lock()
		invCount := len(runtimeFake.invocations)
		afterCount := runtimeFake.afterTurns
		runtimeFake.mu.Unlock()
		return invCount >= 2 && afterCount >= 2
	})
	agent.Jobs.Wait()

	runtimeFake.mu.Lock()
	defer runtimeFake.mu.Unlock()
	if len(runtimeFake.invocations) != 2 {
		t.Fatalf("expected 2 invocations, got %d", len(runtimeFake.invocations))
	}
	for _, inv := range runtimeFake.invocations {
		if inv.model == FreeRouter {
			if inv.hasKey {
				t.Fatalf("sibling non-API session (%s) received GOOGLE_GENERATIVE_AI_API_KEY", sib.Job)
			}
			if _, ok := envLookup(inv.env, "GEMINI_API_KEY"); ok {
				t.Fatalf("sibling non-API session (%s) received GEMINI_API_KEY", sib.Job)
			}
			if _, ok := envLookup(inv.env, "GOOGLE_API_KEY"); ok {
				t.Fatalf("sibling non-API session (%s) received GOOGLE_API_KEY", sib.Job)
			}
			if val, ok := envLookup(inv.env, "OPENROUTER_API_KEY"); !ok || val != "sk-or-ambient-openrouter" {
				t.Fatalf("sibling openrouter session (%s) lost OPENROUTER_API_KEY: ok=%v", sib.Job, ok)
			}
		}
		if inv.model == "google/gemini-2.5-pro" {
			if !inv.hasKey || inv.keyValue != rawKey {
				t.Fatalf("API session (%s) missing expected GOOGLE_GENERATIVE_AI_API_KEY", apiSess.Job)
			}
			for _, thirdParty := range []string{"OPENROUTER_API_KEY", "ANTHROPIC_API_KEY", "GEMINI_API_KEY", "GOOGLE_API_KEY"} {
				if _, ok := envLookup(inv.env, thirdParty); ok {
					t.Fatalf("API session (%s) inherited third-party key %s", apiSess.Job, thirdParty)
				}
			}
		}
	}
	if got := os.Getenv("GOOGLE_GENERATIVE_AI_API_KEY"); got != ambientLeak {
		t.Fatalf("connector process env mutated: %q", got)
	}
}

func TestGoogleAPIKeyLaunchRestartWakeAndNoLeak(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	bin := filepath.Join(dir, "opencode")
	if err := os.WriteFile(bin, []byte("opencode"), 0o755); err != nil {
		t.Fatal(err)
	}
	repo := filepath.Join(dir, "repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}

	rawKey := "AIza" + "SyLaunchRestartWakeNoLeak00001"
	keyPath := writeTestGoogleKeyFile(t, dir, "google.key", rawKey, 0o600)
	prov := newTestGoogleProvider(t, &config.AccountConfig{KeyFile: keyPath})
	_, accountKey := findGoogleAPIAccount(t, prov)

	runtimeFake := &fakeOpenCodeRuntime{
		notify: make(chan struct{}, 16),
		nextTurn: func(inv recordedOpenCodeInvocation) (string, string, error) {
			return `{"type":"step_start","sessionID":"ses_googleapi1234"}` + "\n" +
				`{"type":"text","sessionID":"ses_googleapi1234","part":{"text":"done with ` + rawKey + `"}}` + "\n" +
				`{"type":"step_finish","sessionID":"ses_googleapi1234","part":{"reason":"stop","tokens":{"total":42,"input":20,"output":22}}}`, "stderr " + rawKey, nil
		},
	}

	agent := newGoogleAPITestAgent(t, dir, bin, repo, &config.ToolConfig{}, prov, runtimeFake)
	agent.Declare = func(sig contract.Signal) (contract.Declared, error) {
		return contract.Declared{SessionID: 501, Code: "c501"}, nil
	}

	sess, err := agent.Launch(contract.Launch{
		Folder:      repo,
		Provider:    "google",
		Model:       "google/gemini-2.5-pro",
		AccountKey:  accountKey,
		AccountType: string(apiv3.ToolAccountTypeAPI),
		Role:        "worker",
	})
	if err != nil {
		t.Fatalf("Launch failed: %v", err)
	}
	t.Cleanup(func() {
		_, _ = agent.Terminate(contract.TerminateTarget{Job: sess.Job})
	})

	awaitUntil(t, runtimeFake.notify, "attached session ses_googleapi1234", func() bool {
		agent.Mu.Lock()
		conv := agent.Convs[sess.Job]
		attached := conv != nil && conv.Conversation == "ses_googleapi1234"
		agent.Mu.Unlock()
		return attached && runtimeFake.afterTurnsCount() >= 1
	})
	agent.Jobs.Wait()

	restarted := newGoogleAPITestAgent(t, dir, bin, repo, &config.ToolConfig{}, prov, runtimeFake)
	del, err := restarted.OpenDelivery(&contract.LocalSession{
		Key:           sess.Job,
		SessionID:     501,
		WithSessionID: true,
	}, contract.Signal{Key: sess.Job, SessionID: 501, WithSessionID: true})
	if err != nil {
		t.Fatalf("OpenDelivery after restart failed: %v", err)
	}
	t.Cleanup(func() {
		_ = del.Close()
	})
	t.Cleanup(func() {
		_, _ = restarted.Terminate(contract.TerminateTarget{Job: sess.Job})
	})
	if err := del.Deliver("wake up", &contract.DeliveryMessage{ID: "msg-1"}); err != nil {
		t.Fatalf("Deliver failed: %v", err)
	}

	awaitUntil(t, runtimeFake.notify, "2 invocations (launch + wake)", func() bool {
		runtimeFake.mu.Lock()
		invCount := len(runtimeFake.invocations)
		afterCount := runtimeFake.afterTurns
		runtimeFake.mu.Unlock()
		return invCount >= 2 && afterCount >= 2
	})
	restarted.Jobs.Wait()

	runtimeFake.mu.Lock()
	if len(runtimeFake.invocations) != 2 {
		runtimeFake.mu.Unlock()
		t.Fatalf("expected 2 invocations (launch + wake), got %d", len(runtimeFake.invocations))
	}
	for i, inv := range runtimeFake.invocations {
		if !inv.hasKey || inv.keyValue != rawKey {
			runtimeFake.mu.Unlock()
			t.Fatalf("invocation %d missing injected key", i)
		}
	}
	if runtimeFake.invocations[1].session != "ses_googleapi1234" {
		runtimeFake.mu.Unlock()
		t.Fatalf("wake invocation did not resume ses_googleapi1234: %v", runtimeFake.invocations[1].argv)
	}
	runtimeFake.mu.Unlock()

	stateBytes, err := os.ReadFile(filepath.Join(dir, "opencode.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(stateBytes), rawKey) {
		t.Fatalf("opencode.json leaked raw API key: %s", string(stateBytes))
	}
	for _, journalLine := range runtimeFake.snapshotJournals() {
		if strings.Contains(journalLine, rawKey) {
			t.Fatalf("journal leaked raw API key: %s", journalLine)
		}
	}
	for _, turnRes := range runtimeFake.snapshotTurns() {
		if strings.Contains(turnRes.Cause, rawKey) {
			t.Fatalf("TurnResult leaked raw API key: %s", turnRes.Cause)
		}
	}
	var maskedBuf bytes.Buffer
	maskWriter := maskedWriter(&maskedBuf, "relaypw", rawKey)
	_, _ = maskWriter.Write([]byte("log line with " + rawKey + " and relaypw\n"))
	_ = maskWriter.Close()
	if strings.Contains(maskedBuf.String(), rawKey) || strings.Contains(maskedBuf.String(), "relaypw") {
		t.Fatalf("maskedWriter leaked secret: %q", maskedBuf.String())
	}
}

func TestGoogleAPIKeyMissingUnsafeRefusedAndExhaustedErrors(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	bin := filepath.Join(dir, "opencode")
	if err := os.WriteFile(bin, []byte("opencode"), 0o755); err != nil {
		t.Fatal(err)
	}
	repo := filepath.Join(dir, "repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}

	rawKey := "AIza" + "SyErrorCasesOpenCodeKey0000001"
	keyPath := writeTestGoogleKeyFile(t, dir, "google.key", rawKey, 0o600)
	prov := newTestGoogleProvider(t, &config.AccountConfig{KeyFile: keyPath})
	_, accountKey := findGoogleAPIAccount(t, prov)

	if runtime.GOOS != "windows" {
		if err := os.Chmod(keyPath, 0o644); err != nil {
			t.Fatal(err)
		}
		rtUnsafe := &fakeOpenCodeRuntime{}
		aUnsafe := newGoogleAPITestAgent(t, dir, bin, repo, &config.ToolConfig{}, prov, rtUnsafe)
		_, err := aUnsafe.Launch(contract.Launch{
			Folder:      repo,
			Provider:    "google",
			Model:       "google/gemini-2.5-pro",
			AccountKey:  accountKey,
			AccountType: string(apiv3.ToolAccountTypeAPI),
		})
		var ref *contract.Refusal
		if !errors.As(err, &ref) || ref.Code != apiv3.CodeAccountCredentialUnavailable {
			t.Fatalf("unsafe perms Launch err = %v, want %q", err, apiv3.CodeAccountCredentialUnavailable)
		}
		if len(rtUnsafe.invocations) != 0 {
			t.Fatalf("expected 0 OpenCode invocations on unsafe perms launch")
		}
		if err := os.Chmod(keyPath, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	var runtimeFake *fakeOpenCodeRuntime
	runtimeFake = &fakeOpenCodeRuntime{
		mode:   "refused",
		notify: make(chan struct{}, 16),
		nextTurn: func(inv recordedOpenCodeInvocation) (string, string, error) {
			if runtimeFake.getMode() == "refused" {
				return `{"type":"step_start","sessionID":"ses_err12345678"}` + "\n" +
					`{"type":"error","sessionID":"ses_err12345678","error":{"name":"APIError","data":{"message":"API key not valid. Please pass a valid API key.","statusCode":400}}}`, "", errors.New("exit 1")
			}
			return `{"type":"step_start","sessionID":"ses_err12345678"}` + "\n" +
				`{"type":"error","sessionID":"ses_err12345678","error":{"name":"APIError","data":{"message":"RESOURCE_EXHAUSTED: quota exceeded","statusCode":429}}}`, "", errors.New("exit 1")
		},
	}
	agent := newGoogleAPITestAgent(t, dir, bin, repo, &config.ToolConfig{}, prov, runtimeFake)
	agent.Declare = func(sig contract.Signal) (contract.Declared, error) {
		return contract.Declared{SessionID: 777, Code: "c777"}, nil
	}

	sess, err := agent.Launch(contract.Launch{
		Folder:      repo,
		Provider:    "google",
		Model:       "google/gemini-2.5-pro",
		AccountKey:  accountKey,
		AccountType: string(apiv3.ToolAccountTypeAPI),
	})
	if err != nil {
		t.Fatalf("Launch failed: %v", err)
	}
	t.Cleanup(func() {
		_, _ = agent.Terminate(contract.TerminateTarget{Job: sess.Job})
	})
	awaitUntil(t, runtimeFake.notify, "refused turn result", func() bool {
		return len(runtimeFake.snapshotTurns()) >= 1 && runtimeFake.afterTurnsCount() >= 1
	})
	agent.Jobs.Wait()
	turns := runtimeFake.snapshotTurns()
	if len(turns) == 0 || !contract.SignInNeeded(turns[0].Cause) || contract.ClassifyFailure(turns[0].Cause) != apiv3.TurnFailureSignIn {
		t.Fatalf("refused key turn = %+v, want SignInNeeded", turns)
	}

	runtimeFake.setMode("exhausted")
	agent.Mu.Lock()
	conv := agent.Convs[sess.Job]
	agent.Mu.Unlock()
	agent.attach(conv, "ses_err12345678", "test")
	del, err := agent.OpenDelivery(&contract.LocalSession{
		Key:           sess.Job,
		SessionID:     777,
		WithSessionID: true,
	}, contract.Signal{Key: sess.Job, SessionID: 777, WithSessionID: true})
	if err != nil {
		t.Fatalf("OpenDelivery failed: %v", err)
	}
	t.Cleanup(func() {
		_ = del.Close()
	})
	if err := del.Deliver("go", &contract.DeliveryMessage{ID: "msg-429"}); err != nil {
		t.Fatalf("Deliver failed: %v", err)
	}
	awaitUntil(t, runtimeFake.notify, "429 credit + turn result", func() bool {
		return len(runtimeFake.snapshotCredits()) >= 1 && len(runtimeFake.snapshotTurns()) >= 2 && runtimeFake.afterTurnsCount() >= 2
	})
	agent.Jobs.Wait()
	credits := runtimeFake.snapshotCredits()
	turns = runtimeFake.snapshotTurns()
	if len(credits) == 0 || credits[0].Provider != "google" || credits[0].Tool != Tool || credits[0].SessionID != 777 {
		t.Fatalf("expected scoped OutOfCreditEvent for google/opencode/777, got %+v", credits)
	}
	if !turns[len(turns)-1].PlanExhausted {
		t.Fatalf("expected PlanExhausted=true on 429 turn: %+v", turns[len(turns)-1])
	}

	rtMissing := &fakeOpenCodeRuntime{
		notify: make(chan struct{}, 16),
		nextTurn: func(inv recordedOpenCodeInvocation) (string, string, error) {
			return `{"type":"step_start","sessionID":"ses_ok12345678"}` + "\n" +
				`{"type":"text","sessionID":"ses_ok12345678","part":{"text":"ok"}}` + "\n" +
				`{"type":"step_finish","sessionID":"ses_ok12345678","part":{"reason":"stop","tokens":{"total":10,"input":5,"output":5}}}`, "", nil
		},
	}
	dirMissing := t.TempDir()
	keyPathMissing := writeTestGoogleKeyFile(t, dirMissing, "google.key", rawKey, 0o600)
	provMissing := newTestGoogleProvider(t, &config.AccountConfig{KeyFile: keyPathMissing})
	_, accountKeyMissing := findGoogleAPIAccount(t, provMissing)
	aMissing := newGoogleAPITestAgent(t, dirMissing, bin, repo, &config.ToolConfig{}, provMissing, rtMissing)
	aMissing.Declare = func(sig contract.Signal) (contract.Declared, error) {
		return contract.Declared{SessionID: 888, Code: "c888"}, nil
	}
	sessMissing, err := aMissing.Launch(contract.Launch{
		Folder:      repo,
		Provider:    "google",
		Model:       "google/gemini-2.5-pro",
		AccountKey:  accountKeyMissing,
		AccountType: string(apiv3.ToolAccountTypeAPI),
	})
	if err != nil {
		t.Fatalf("Launch for missing-wake test failed: %v", err)
	}
	t.Cleanup(func() {
		_, _ = aMissing.Terminate(contract.TerminateTarget{Job: sessMissing.Job})
	})
	awaitUntil(t, rtMissing.notify, "attached session ses_ok12345678", func() bool {
		aMissing.Mu.Lock()
		missingConv := aMissing.Convs[sessMissing.Job]
		attached := missingConv != nil && missingConv.Conversation == "ses_ok12345678"
		aMissing.Mu.Unlock()
		return attached && rtMissing.afterTurnsCount() >= 1
	})
	aMissing.Jobs.Wait()
	if err := os.Remove(keyPathMissing); err != nil {
		t.Fatal(err)
	}
	delMissing, err := aMissing.OpenDelivery(&contract.LocalSession{
		Key:           sessMissing.Job,
		SessionID:     888,
		WithSessionID: true,
	}, contract.Signal{Key: sessMissing.Job, SessionID: 888, WithSessionID: true})
	if err != nil {
		t.Fatalf("OpenDelivery for missing-wake test failed: %v", err)
	}
	t.Cleanup(func() {
		_ = delMissing.Close()
	})
	rtMissing.mu.Lock()
	beforeWake := len(rtMissing.invocations)
	rtMissing.mu.Unlock()
	if err := delMissing.Deliver("wake", &contract.DeliveryMessage{ID: "msg-missing"}); err != nil {
		t.Fatalf("Deliver on missing key failed: %v", err)
	}
	awaitUntil(t, rtMissing.notify, "missing-key wake turn result", func() bool {
		return len(rtMissing.snapshotTurns()) >= 1
	})
	aMissing.Jobs.Wait()
	rtMissing.mu.Lock()
	afterWake := len(rtMissing.invocations)
	rtMissing.mu.Unlock()
	if afterWake != beforeWake {
		t.Fatalf("OpenCode must not start when key is missing on wake (invocations %d -> %d)", beforeWake, afterWake)
	}
	turnsMissing := rtMissing.snapshotTurns()
	if len(turnsMissing) == 0 || !contract.SignInNeeded(turnsMissing[len(turnsMissing)-1].Cause) {
		t.Fatalf("missing key on wake must report SignInNeeded: %+v", turnsMissing)
	}
}
