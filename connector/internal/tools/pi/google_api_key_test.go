package pi

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"odea/connector/internal/config"
	"odea/connector/internal/contract"
	"odea/connector/internal/providers"
	"odea/connector/internal/testhome"
	"odea/connector/internal/tools/turnspine"
	"odea/shared/apiv3"
)

type fakePiInvocation struct {
	mode      string
	sessionID string
	model     string
	keyTag    string
}

type fakePiBench struct {
	root        string
	repo        string
	fakeBin     string
	keyFileOne  string
	keyFileTwo  string
	rawKeyOne   string
	rawKeyTwo   string
	fpOne       string
	fpTwo       string
	provider    *providers.Google
	agent       *Agent
	modeMu      sync.Mutex
	behavior    string
	auditMu     sync.Mutex
	invocations []fakePiInvocation
	journalsMu  sync.Mutex
	journals    []string
	turnsMu     sync.Mutex
	turns       []contract.TurnResult
	oocMu       sync.Mutex
	oocEvents   []contract.OutOfCreditEvent
}

func sha256Short(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:8])
}

func envLookup(env []string, name string) (string, bool) {
	for _, entry := range env {
		key, val, ok := strings.Cut(entry, "=")
		if ok && key == name {
			return val, true
		}
	}
	return "", false
}

func flagValue(argv []string, flagName string) string {
	for idx := 0; idx+1 < len(argv); idx++ {
		if argv[idx] == flagName {
			return argv[idx+1]
		}
	}
	return ""
}

func (b *fakePiBench) classifyEnvKey(env []string) string {
	val, present := envLookup(env, "GEMINI_API_KEY")
	if !present || val == "" {
		return "absent"
	}
	switch val {
	case b.rawKeyOne:
		return "key1:" + sha256Short(b.rawKeyOne)
	case b.rawKeyTwo:
		return "key2:" + sha256Short(b.rawKeyTwo)
	default:
		return "other"
	}
}

func (b *fakePiBench) setBehavior(mode string) {
	b.modeMu.Lock()
	b.behavior = mode
	b.modeMu.Unlock()
}

func (b *fakePiBench) currentBehavior() string {
	b.modeMu.Lock()
	defer b.modeMu.Unlock()
	if b.behavior == "" {
		return "ok"
	}
	return b.behavior
}

func (b *fakePiBench) recordInvocation(inv fakePiInvocation) {
	b.auditMu.Lock()
	b.invocations = append(b.invocations, inv)
	b.auditMu.Unlock()
}

func (b *fakePiBench) snapshotInvocations() []fakePiInvocation {
	b.auditMu.Lock()
	defer b.auditMu.Unlock()
	out := make([]fakePiInvocation, len(b.invocations))
	copy(out, b.invocations)
	return out
}

func (b *fakePiBench) runFakeModels(_ string, env []string) ([]verboseModel, error) {
	keyTag := b.classifyEnvKey(env)
	b.recordInvocation(fakePiInvocation{mode: "rpc", keyTag: keyTag})
	models := []verboseModel{
		{ID: "google/gemma-4-26b-a4b-it:free", Name: "Gemma 4 Free", Provider: "openrouter", ContextWindow: 262144},
	}
	if keyTag != "absent" {
		models = append([]verboseModel{
			{ID: "gemini-2.5-pro", Name: "Gemini 2.5 Pro", Provider: "google", ContextWindow: 1048576},
		}, models...)
	}
	return models, nil
}

func (b *fakePiBench) runFakeTurn(argv []string, folder string, env []string, _, output, _ string) (currentTurn, error) {
	engineArgv := argv
	if isRelayLaunch(argv) {
		for idx, arg := range argv {
			if arg == "--" && idx+1 < len(argv) {
				engineArgv = argv[idx+1:]
				break
			}
		}
	}
	sessionDir := flagValue(engineArgv, "--session-dir")
	sessionID := flagValue(engineArgv, "--session-id")
	model := flagValue(engineArgv, "--model")
	keyTag := b.classifyEnvKey(env)
	b.recordInvocation(fakePiInvocation{
		mode:      "turn",
		sessionID: sessionID,
		model:     model,
		keyTag:    keyTag,
	})

	if err := os.MkdirAll(filepath.Dir(output), 0o700); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(sessionDir, 0o700); err != nil {
		return nil, err
	}
	prov, modelID, _ := strings.Cut(model, "/")
	sessFile := filepath.Join(sessionDir, "2026-12-29T00_00_00_000Z_"+sessionID+".jsonl")
	if _, err := os.Stat(sessFile); errors.Is(err, fs.ErrNotExist) {
		header := fmt.Sprintf(
			"{\"type\":\"session\",\"version\":3,\"id\":%q,\"cwd\":%q}\n{\"type\":\"model_change\",\"provider\":%q,\"modelId\":%q}\n",
			sessionID, folder, prov, modelID,
		)
		if err := os.WriteFile(sessFile, []byte(header), 0o600); err != nil {
			return nil, err
		}
	}

	var events string
	switch b.currentBehavior() {
	case "refused":
		events = fmt.Sprintf(
			"{\"type\":\"session\",\"id\":%q,\"cwd\":%q}\n"+
				"{\"type\":\"message_end\",\"message\":{\"role\":\"assistant\",\"provider\":\"google\",\"model\":\"gemini-2.5-pro\",\"stopReason\":\"error\",\"errorMessage\":\"400: {\\\"error\\\":{\\\"code\\\":400,\\\"message\\\":\\\"API key not valid. Please pass a valid API key.\\\",\\\"status\\\":\\\"INVALID_ARGUMENT\\\",\\\"details\\\":[{\\\"reason\\\":\\\"API_KEY_INVALID\\\"}]}}\"}}\n"+
				"{\"type\":\"agent_settled\",\"aborted\":false}\n",
			sessionID, folder,
		)
	case "exhausted":
		events = fmt.Sprintf(
			"{\"type\":\"session\",\"id\":%q,\"cwd\":%q}\n"+
				"{\"type\":\"message_end\",\"message\":{\"role\":\"assistant\",\"provider\":\"google\",\"model\":\"gemini-2.5-pro\",\"stopReason\":\"error\",\"errorMessage\":\"429: {\\\"error\\\":{\\\"code\\\":429,\\\"message\\\":\\\"You exceeded your current quota, please check your plan and billing details.\\\",\\\"status\\\":\\\"RESOURCE_EXHAUSTED\\\"}}\"}}\n"+
				"{\"type\":\"agent_settled\",\"aborted\":false}\n",
			sessionID, folder,
		)
	default:
		msgLine := fmt.Sprintf(
			"{\"type\":\"message\",\"message\":{\"role\":\"assistant\",\"provider\":%q,\"model\":%q,\"usage\":{\"input\":120,\"output\":30,\"cacheRead\":40,\"cacheWrite\":0,\"totalTokens\":190},\"stopReason\":\"stop\",\"content\":[{\"type\":\"text\",\"text\":\"REPLY:%s\"}]}}\n",
			prov, modelID, keyTag,
		)
		fileHandle, err := os.OpenFile(sessFile, os.O_WRONLY|os.O_APPEND, 0o600)
		if err != nil {
			return nil, err
		}
		_, writeErr := fileHandle.WriteString(msgLine)
		closeErr := fileHandle.Close()
		if writeErr != nil {
			return nil, writeErr
		}
		if closeErr != nil {
			return nil, closeErr
		}
		events = fmt.Sprintf(
			"{\"type\":\"session\",\"id\":%q,\"cwd\":%q}\n"+
				"{\"type\":\"message_end\",\"message\":{\"role\":\"assistant\",\"provider\":%q,\"model\":%q,\"usage\":{\"input\":120,\"output\":30,\"cacheRead\":40,\"cacheWrite\":0,\"totalTokens\":190},\"stopReason\":\"stop\",\"content\":[{\"type\":\"text\",\"text\":\"REPLY:%s\"}]}}\n"+
				"{\"type\":\"agent_settled\",\"aborted\":false}\n",
			sessionID, folder, prov, modelID, keyTag,
		)
	}
	if err := os.WriteFile(output, []byte(events), 0o600); err != nil {
		return nil, err
	}
	return newFakeTurn(events), nil
}

func newFakePiBench(t *testing.T) *fakePiBench {
	t.Helper()
	root := t.TempDir()
	testhome.Set(t, root)
	repo := filepath.Join(root, "repo")
	if err := os.MkdirAll(repo, 0o700); err != nil {
		t.Fatal(err)
	}
	rawKeyOne := "AIza" + "SyFakePiGoogleKeyPrimary000001"
	rawKeyTwo := "AIza" + "SyFakePiGoogleKeySecond0000002"
	secretsDir := filepath.Join(root, "secrets")
	if err := os.MkdirAll(secretsDir, 0o700); err != nil {
		t.Fatal(err)
	}
	keyFileOne := filepath.Join(secretsDir, "google-1.key")
	keyFileTwo := filepath.Join(secretsDir, "google-2.key")
	if err := os.WriteFile(keyFileOne, []byte(rawKeyOne+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keyFileTwo, []byte(rawKeyTwo+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		_ = os.Chmod(keyFileOne, 0o600)
		_ = os.Chmod(keyFileTwo, 0o600)
	}
	fakeBin := filepath.Join(root, "pi")
	if err := os.WriteFile(fakeBin, []byte("fake pi binary\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	googleConf := &config.AccountConfig{
		KeyFile: keyFileOne,
		Label:   "Google API #1",
		KeyFiles: []*config.AccountConfig{
			{KeyFile: keyFileTwo, Label: "Google API #2"},
		},
	}
	allProvs := providers.All(&config.MachineConfig{
		Accounts: map[string]*config.AccountConfig{"google": googleConf},
	}, "")
	var googleProv *providers.Google
	for _, prov := range allProvs {
		if cast, ok := prov.(*providers.Google); ok {
			googleProv = cast
			break
		}
	}
	if googleProv == nil {
		t.Fatal("google provider not registered")
	}

	bench := &fakePiBench{
		root:       root,
		repo:       repo,
		fakeBin:    fakeBin,
		keyFileOne: keyFileOne,
		keyFileTwo: keyFileTwo,
		rawKeyOne:  rawKeyOne,
		rawKeyTwo:  rawKeyTwo,
		fpOne:      providers.GoogleAPIKeyFingerprint(rawKeyOne),
		fpTwo:      providers.GoogleAPIKeyFingerprint(rawKeyTwo),
		provider:   googleProv,
	}
	bench.agent = bench.buildAgent(t, nil)
	return bench
}

func (b *fakePiBench) buildAgent(t *testing.T, extraEnv map[string]string) *Agent {
	t.Helper()
	mach := &fakeMachine{live: map[int]bool{}}
	agent := &Agent{
		Core: turnspine.NewCore[*conversation](Tool, mach, &config.ToolConfig{
			Binary: b.fakeBin,
			Env:    extraEnv,
		}, func(line string) {
			b.journalsMu.Lock()
			b.journals = append(b.journals, line)
			b.journalsMu.Unlock()
		}),
		sessionsDir: filepath.Join(b.root, "pi-sessions"),
		queryModels: b.runFakeModels,
	}
	agent.wire()
	agent.Goos = "linux"
	agent.Home = b.root
	agent.TurnsFolder = filepath.Join(b.root, "pi-tours")
	agent.FileState = filepath.Join(b.root, "pi.json")
	agent.FollowStep = time.Millisecond
	agent.KeyRe = KeyRe
	agent.Discarded = discardedEnv
	agent.Wrap = wrapCommand
	agent.OffService = nil
	agent.LaunchFile = b.runFakeTurn
	agent.Candidates = func() []string { return []string{b.fakeBin} }
	agent.GitRoot = func(cwd string) string {
		if strings.HasPrefix(cwd, b.repo) {
			return b.repo
		}
		return ""
	}
	agent.WorkRoot = agent.GitRoot
	agent.Declare = func(sig contract.Signal) (contract.Declared, error) {
		return contract.Declared{SessionID: 7, Code: "gapi1", Welcome: "welcome", Served: true, Wakeup: "wake"}, nil
	}
	agent.Trust = func(folder string) bool { return true }
	agent.Checked = func(repo string) bool { return true }
	agent.readAuth = func() map[string]bool { return map[string]bool{"openrouter": true} }
	agent.getenv = func(string) string { return "" }
	agent.OnTurn(func(res contract.TurnResult) {
		b.turnsMu.Lock()
		b.turns = append(b.turns, res)
		b.turnsMu.Unlock()
	})
	agent.OnScopedPlanExhausted(func(ev contract.OutOfCreditEvent) {
		b.oocMu.Lock()
		b.oocEvents = append(b.oocEvents, ev)
		b.oocMu.Unlock()
	})
	agent.WireAccountSecrets(
		func(provider, accountKey string) (contract.AccountSecret, error) {
			if strings.EqualFold(provider, "google") {
				return b.provider.ResolveAccountSecret(accountKey)
			}
			return contract.AccountSecret{}, &contract.AccountSecretError{
				Code:   contract.SecretUnknownAccount,
				Reason: "authentication required: unknown provider",
			}
		},
		func(provider string) bool {
			return strings.EqualFold(provider, "google") && b.provider.HasAPIAccounts()
		},
	)
	return agent
}

func (b *fakePiBench) waitFirstDone(t *testing.T, agent *Agent, key string) {
	t.Helper()
	agent.Mu.Lock()
	conv := agent.Convs[key]
	agent.Mu.Unlock()
	if conv == nil {
		t.Fatalf("conversation %q missing", key)
	}
	select {
	case <-conv.FirstDone:
	case <-time.After(5 * time.Second):
		t.Fatalf("first turn for %q timed out", key)
	}
}

func TestGoogleAPIKeyFakePiLaunchReadSleepWakeAndIsolation(t *testing.T) {
	ambientLeak := "AIza" + "SyAmbientEnvMustNotLeak0000009"
	t.Setenv("GEMINI_API_KEY", ambientLeak)

	bench := newFakePiBench(t)
	bench.agent = bench.buildAgent(t, map[string]string{"GEMINI_API_KEY": ambientLeak})

	apiCatalog := bench.agent.CatalogModelsForAccount(contract.AccountCatalogSpec{
		Provider: "google", AccountKey: bench.fpOne, AccountType: string(apiv3.ToolAccountTypeAPI), Payer: apiv3.AllowancePayerPaid,
	})
	if len(apiCatalog) != 1 || apiCatalog[0].ID != "google/gemini-2.5-pro" || apiCatalog[0].Window != 1048576 {
		t.Fatalf("expected google catalog for API account, got %+v", apiCatalog)
	}
	if nonAPICatalog := bench.agent.CatalogModelsFor("google"); len(nonAPICatalog) != 0 {
		t.Fatalf("non-API google catalog must be empty without auth.json, got %+v", nonAPICatalog)
	}
	openRouterCatalog := bench.agent.CatalogModelsFor("openrouter")
	if len(openRouterCatalog) != 1 || openRouterCatalog[0].ID != "openrouter/google/gemma-4-26b-a4b-it:free" {
		t.Fatalf("expected non-API openrouter catalog, got %+v", openRouterCatalog)
	}
	seenNonAPIRPC := false
	for _, inv := range bench.snapshotInvocations() {
		if inv.mode == "rpc" && inv.keyTag == "absent" {
			seenNonAPIRPC = true
		}
		if inv.mode == "rpc" && inv.keyTag == "other" {
			t.Fatalf("ambient GEMINI_API_KEY leaked into non-API allModels rpc call")
		}
	}
	if !seenNonAPIRPC {
		t.Fatalf("expected non-API allModels rpc invocation without GEMINI_API_KEY")
	}

	launchedOne, err := bench.agent.Launch(contract.Launch{
		Folder:      bench.repo,
		Provider:    "google",
		AccountKey:  bench.fpOne,
		AccountType: string(apiv3.ToolAccountTypeAPI),
		Model:       "google/gemini-2.5-pro",
		Instruction: "first turn on key one",
	})
	if err != nil {
		t.Fatalf("launch on key one failed: %v", err)
	}
	bench.waitFirstDone(t, bench.agent, launchedOne.SessionKey)

	sessOne := &contract.LocalSession{Tool: Tool, Key: launchedOne.SessionKey}
	if gotModel, _ := bench.agent.ReadModel(sessOne); gotModel != "google/gemini-2.5-pro" {
		t.Fatalf("ReadModel = %q, want google/gemini-2.5-pro", gotModel)
	}
	toks, err := bench.agent.ReadTokens(sessOne)
	if err != nil || toks == nil || toks.Input != 120 || toks.Output != 30 || toks.CacheRead != 40 || toks.Requests != 1 {
		t.Fatalf("ReadTokens = %+v err=%v", toks, err)
	}
	ctxFill, err := bench.agent.ReadContext(sessOne)
	if err != nil || ctxFill == nil || ctxFill.Used != 190 || ctxFill.Max != 1048576 {
		t.Fatalf("ReadContext = %+v err=%v", ctxFill, err)
	}

	siblingOpenRouter, err := bench.agent.Launch(contract.Launch{
		Folder:      bench.repo,
		Provider:    "openrouter",
		AccountKey:  "openrouter:key:0123456789abcdef",
		AccountType: string(apiv3.ToolAccountTypeSubscription),
		Model:       "openrouter/google/gemma-4-26b-a4b-it:free",
		Instruction: "sibling session without google key",
	})
	if err != nil {
		t.Fatalf("sibling openrouter launch failed: %v", err)
	}
	bench.waitFirstDone(t, bench.agent, siblingOpenRouter.SessionKey)

	siblingKeyTwo, err := bench.agent.Launch(contract.Launch{
		Folder:      bench.repo,
		Provider:    "google",
		AccountKey:  bench.fpTwo,
		AccountType: string(apiv3.ToolAccountTypeAPI),
		Model:       "google/gemini-2.5-pro",
		Instruction: "sibling session on second google key",
	})
	if err != nil {
		t.Fatalf("launch on key two failed: %v", err)
	}
	bench.waitFirstDone(t, bench.agent, siblingKeyTwo.SessionKey)

	restarted := bench.buildAgent(t, map[string]string{"GEMINI_API_KEY": ambientLeak})
	restarted.load()
	restarted.Mu.Lock()
	reloadedConv := restarted.Convs[launchedOne.SessionKey]
	restarted.Mu.Unlock()
	if reloadedConv == nil || reloadedConv.SpineAccountKey() != bench.fpOne ||
		reloadedConv.SpineAccountType() != string(apiv3.ToolAccountTypeAPI) {
		t.Fatalf("persisted record lost API account binding: %+v", reloadedConv)
	}
	wakeRes := restarted.RunBatch(launchedOne.SessionKey, []turnspine.Entry{
		{ID: "msg-wake-1", Thread: "7303", Text: "wake after sleep"},
	})
	if wakeRes.Outcome != turnspine.TurnEntered {
		t.Fatalf("wake turn failed: %+v", wakeRes)
	}
	toksAfterWake, err := restarted.ReadTokens(sessOne)
	if err != nil || toksAfterWake == nil || toksAfterWake.Requests != 2 {
		t.Fatalf("expected 2 requests after wake turn, got %+v err=%v", toksAfterWake, err)
	}

	if gotAmbient := os.Getenv("GEMINI_API_KEY"); gotAmbient != ambientLeak {
		t.Fatalf("connector process GEMINI_API_KEY mutated: %q", gotAmbient)
	}

	wantOne := "key1:" + sha256Short(bench.rawKeyOne)
	wantTwo := "key2:" + sha256Short(bench.rawKeyTwo)
	seenLaunchOne, seenWakeOne, seenSiblingAbsent, seenKeyTwo := 0, 0, 0, 0
	for _, inv := range bench.snapshotInvocations() {
		if inv.mode != "turn" {
			continue
		}
		switch inv.sessionID {
		case launchedOne.SessionKey:
			if inv.keyTag != wantOne {
				t.Fatalf("session one received wrong key tag %q, want %q", inv.keyTag, wantOne)
			}
			if seenLaunchOne == 0 {
				seenLaunchOne++
			} else {
				seenWakeOne++
			}
		case siblingOpenRouter.SessionKey:
			if inv.keyTag != "absent" {
				t.Fatalf("sibling non-API session received GEMINI_API_KEY (%q)", inv.keyTag)
			}
			seenSiblingAbsent++
		case siblingKeyTwo.SessionKey:
			if inv.keyTag != wantTwo {
				t.Fatalf("second key session received wrong key tag %q, want %q", inv.keyTag, wantTwo)
			}
			seenKeyTwo++
		}
	}
	if seenLaunchOne != 1 || seenWakeOne != 1 || seenSiblingAbsent != 1 || seenKeyTwo != 1 {
		t.Fatalf("unexpected invocation counts launch1=%d wake1=%d sibling=%d key2=%d",
			seenLaunchOne, seenWakeOne, seenSiblingAbsent, seenKeyTwo)
	}

	assertNoKeyLeakInBench(t, bench)
}

func TestGoogleAPIKeyMissingUnsafeRefusedAndExhausted(t *testing.T) {
	bench := newFakePiBench(t)

	var ref *contract.Refusal
	if runtime.GOOS != "windows" {
		if err := os.Chmod(bench.keyFileOne, 0o644); err != nil {
			t.Fatal(err)
		}
		_, err := bench.agent.Launch(contract.Launch{
			Folder:      bench.repo,
			Provider:    "google",
			AccountKey:  bench.fpOne,
			AccountType: string(apiv3.ToolAccountTypeAPI),
			Model:       "google/gemini-2.5-pro",
			Instruction: "should refuse unsafe perms",
		})
		if !errors.As(err, &ref) || ref.Code != apiv3.CodeAccountCredentialUnavailable {
			t.Fatalf("unsafe perms launch err = %v, want coded refusal %q", err, apiv3.CodeAccountCredentialUnavailable)
		}
		if len(bench.snapshotInvocations()) != 0 {
			t.Fatalf("pi must not run when key file has unsafe permissions: %+v", bench.snapshotInvocations())
		}
		if err := os.Chmod(bench.keyFileOne, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	bench.setBehavior("refused")
	launchedRefused, err := bench.agent.Launch(contract.Launch{
		Folder:      bench.repo,
		Provider:    "google",
		AccountKey:  bench.fpOne,
		AccountType: string(apiv3.ToolAccountTypeAPI),
		Model:       "google/gemini-2.5-pro",
		Instruction: "trigger refused key",
	})
	if err != nil {
		t.Fatalf("launch for refused-key scenario failed: %v", err)
	}
	bench.waitFirstDone(t, bench.agent, launchedRefused.SessionKey)
	bench.turnsMu.Lock()
	if len(bench.turns) == 0 {
		bench.turnsMu.Unlock()
		t.Fatal("expected turn failure report for refused key")
	}
	refusedTurn := bench.turns[len(bench.turns)-1]
	bench.turnsMu.Unlock()
	if !contract.SignInNeeded(refusedTurn.Cause) || contract.ClassifyFailure(refusedTurn.Cause) != apiv3.TurnFailureSignIn {
		t.Fatalf("refused key must classify as sign_in: %+v", refusedTurn)
	}

	bench.setBehavior("exhausted")
	launchedExhausted, err := bench.agent.Launch(contract.Launch{
		Folder:      bench.repo,
		Provider:    "google",
		AccountKey:  bench.fpOne,
		AccountType: string(apiv3.ToolAccountTypeAPI),
		Model:       "google/gemini-2.5-pro",
		Instruction: "trigger exhausted key",
	})
	if err != nil {
		t.Fatalf("launch for exhausted-key scenario failed: %v", err)
	}
	bench.waitFirstDone(t, bench.agent, launchedExhausted.SessionKey)
	bench.turnsMu.Lock()
	exhaustedTurn := bench.turns[len(bench.turns)-1]
	bench.turnsMu.Unlock()
	if !exhaustedTurn.PlanExhausted || !strings.Contains(strings.ToLower(exhaustedTurn.Cause), "quota") {
		t.Fatalf("exhausted key must report PlanExhausted with quota cause: %+v", exhaustedTurn)
	}
	bench.oocMu.Lock()
	oocCount := len(bench.oocEvents)
	var lastOOC contract.OutOfCreditEvent
	if oocCount > 0 {
		lastOOC = bench.oocEvents[oocCount-1]
	}
	bench.oocMu.Unlock()
	if oocCount == 0 || lastOOC.Provider != "google" || lastOOC.Tool != Tool || lastOOC.SessionID != 7 {
		t.Fatalf("exhausted key must emit session-scoped OutOfCreditEvent: count=%d ev=%+v", oocCount, lastOOC)
	}

	bench.setBehavior("ok")
	if err := os.Remove(bench.keyFileOne); err != nil {
		t.Fatal(err)
	}
	beforeWakeCalls := len(bench.snapshotInvocations())
	wakeMissing := bench.agent.RunBatch(launchedExhausted.SessionKey, []turnspine.Entry{
		{ID: "msg-missing-key", Thread: "7303", Text: "wake while key deleted"},
	})
	if wakeMissing.Outcome != turnspine.TurnFailed {
		t.Fatalf("wake with deleted key must fail cleanly, got %+v", wakeMissing)
	}
	if len(bench.snapshotInvocations()) != beforeWakeCalls {
		t.Fatal("pi must not execute when key file is deleted before wake")
	}
	bench.turnsMu.Lock()
	missingWakeTurn := bench.turns[len(bench.turns)-1]
	bench.turnsMu.Unlock()
	if !contract.SignInNeeded(missingWakeTurn.Cause) {
		t.Fatalf("missing key on wake must report SignInNeeded cause: %+v", missingWakeTurn)
	}

	if _, err := bench.agent.Launch(contract.Launch{
		Folder:      bench.repo,
		Provider:    "google",
		AccountKey:  bench.fpOne,
		AccountType: string(apiv3.ToolAccountTypeAPI),
		Model:       "google/gemini-2.5-pro",
		Instruction: "launch after delete",
	}); !errors.As(err, &ref) || ref.Code != apiv3.CodeAccountCredentialUnavailable {
		t.Fatalf("missing key launch must refuse with account_credential_unavailable, got %v", err)
	}

	assertNoKeyLeakInBench(t, bench)
}

func assertNoKeyLeakInBench(t *testing.T, bench *fakePiBench) {
	t.Helper()
	secrets := []string{bench.rawKeyOne, bench.rawKeyTwo}
	checkText := func(where, text string) {
		for _, secret := range secrets {
			if strings.Contains(text, secret) {
				t.Fatalf("raw Google API key leaked in %s", where)
			}
		}
	}

	bench.journalsMu.Lock()
	for idx, line := range bench.journals {
		checkText(fmt.Sprintf("journal[%d]", idx), line)
	}
	bench.journalsMu.Unlock()

	bench.turnsMu.Lock()
	if raw, err := json.Marshal(bench.turns); err == nil {
		checkText("turn results", string(raw))
	}
	bench.turnsMu.Unlock()

	bench.oocMu.Lock()
	if raw, err := json.Marshal(bench.oocEvents); err == nil {
		checkText("out-of-credit events", string(raw))
	}
	bench.oocMu.Unlock()

	err := filepath.WalkDir(bench.root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil || entry.IsDir() {
			return walkErr
		}
		if path == bench.keyFileOne || path == bench.keyFileTwo {
			return nil
		}
		raw, readErr := os.ReadFile(path)
		if readErr != nil {
			return nil
		}
		checkText("file "+filepath.Base(path), string(raw))
		return nil
	})
	if err != nil {
		t.Fatalf("walk temp dir: %v", err)
	}
}
