package delivery

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"odea/connector/internal/api"
	"odea/connector/internal/contract"
	"odea/connector/internal/sessionsecrets"
	"odea/shared/apiv3"
)

type deliverySecretRand struct {
	mu sync.Mutex
	n  byte
}

func (r *deliverySecretRand) Read(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.n++
	for i := range p {
		p[i] = r.n + byte(i)
	}
	return len(p), nil
}

func newTestSecretStore(t *testing.T) (*sessionsecrets.Store, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "state", "session_secrets.json")
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	return sessionsecrets.Open(sessionsecrets.Config{
		Path: path,
		Now:  func() time.Time { return now },
		Rand: &deliverySecretRand{},
	}), path
}

func decodePayload(t *testing.T, body any) DeclarationPayload {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	var p DeclarationPayload
	if err := json.Unmarshal(raw, &p); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestDeclarationPreparesConfirmsAdoptedAndChainsPrevious(t *testing.T) {
	store, _ := newTestSecretStore(t)
	var sent []DeclarationPayload
	var nextSID int64 = 61
	var sawPendingOnDisk bool

	a := NewWelcome(rawCall(func(m, path string, body any, _ time.Duration, _ int64) (any, error) {
		p := decodePayload(t, body)
		sent = append(sent, p)
		e, ok, err := store.ByKey("claude-code", "conv-1")
		if err == nil && ok && !e.Pending.Empty() && e.Pending.Reveal() == p.SessionSecret.Reveal() {
			sawPendingOnDisk = true
		}
		sid := nextSID
		nextSID++
		return map[string]any{
			"session_id":             sid,
			"code":                   "dalor",
			"session_secret_outcome": string(apiv3.SessionSecretAdopted),
		}, nil
	}), fakeMachine{}, nil)
	a.Tools = []contract.Tool{&fakeTool{name: "claude-code"}}
	a.Secrets = store

	sig := contract.Signal{Tool: "claude-code", Key: "conv-1", Cwd: "/srv/app"}
	if _, err := a.Declare(sig, "app"); err != nil {
		t.Fatal(err)
	}
	if !sawPendingOnDisk {
		t.Fatal("prepared secret was not written to disk before POST /api/v3/sessions")
	}
	if len(sent) != 1 || sent[0].SessionSecret == "" || sent[0].PreviousSessionSecret != "" {
		t.Fatalf("first declaration secrets = %+v", sent)
	}
	e, ok, err := store.BySession(61)
	if err != nil || !ok || e.Current.Reveal() != sent[0].SessionSecret.Reveal() || !e.Pending.Empty() {
		t.Fatalf("after adopt 1: ok=%v err=%v pendingEmpty=%v", ok, err, e.Pending.Empty())
	}

	if _, err := a.Declare(sig, "app"); err != nil {
		t.Fatal(err)
	}
	if len(sent) != 2 || sent[1].PreviousSessionSecret != sent[0].SessionSecret || sent[1].SessionSecret == "" || sent[1].SessionSecret == sent[0].SessionSecret {
		t.Fatal("second declaration did not chain previous_session_secret and fresh session_secret")
	}
	e, ok, err = store.BySession(62)
	if err != nil || !ok || e.Current.Reveal() != sent[1].SessionSecret.Reveal() || !e.Pending.Empty() {
		t.Fatalf("after adopt 2: ok=%v err=%v pendingEmpty=%v", ok, err, e.Pending.Empty())
	}
}

func TestDeclarationLostResponseThenRetrySendsSamePairForAdoptedAndKept(t *testing.T) {
	t.Run("adopted", func(t *testing.T) {
		store, _ := newTestSecretStore(t)
		var sent []DeclarationPayload
		failFirst := true
		a := NewWelcome(rawCall(func(m, path string, body any, _ time.Duration, _ int64) (any, error) {
			sent = append(sent, decodePayload(t, body))
			if failFirst {
				failFirst = false
				return nil, &api.Unreachable{Reason: "connection reset"}
			}
			return map[string]any{
				"session_id":             71,
				"session_secret_outcome": string(apiv3.SessionSecretAdopted),
			}, nil
		}), fakeMachine{}, nil)
		a.Tools = []contract.Tool{&fakeTool{name: "claude-code"}}
		a.Secrets = store

		sig := contract.Signal{Tool: "claude-code", Key: "conv-retry-adopt", Cwd: "/srv/app"}
		if _, err := a.Declare(sig, "app"); err == nil {
			t.Fatal("expected first attempt to fail")
		}
		if _, err := a.Declare(sig, "app"); err != nil {
			t.Fatal(err)
		}
		if len(sent) != 2 || sent[0].SessionSecret != sent[1].SessionSecret || sent[0].PreviousSessionSecret != sent[1].PreviousSessionSecret {
			t.Fatal("retry after lost response did not send the same pair")
		}
		e, ok, _ := store.BySession(71)
		if !ok || e.Current.Reveal() != sent[0].SessionSecret.Reveal() || !e.Pending.Empty() {
			t.Fatal("confirmed secret mismatch after retry")
		}
	})

	t.Run("kept", func(t *testing.T) {
		store, _ := newTestSecretStore(t)
		first, _ := store.Prepare("claude-code", "conv-retry-kept")
		if err := store.Confirm("claude-code", "conv-retry-kept", 80); err != nil {
			t.Fatal(err)
		}
		var sent []DeclarationPayload
		failFirst := true
		a := NewWelcome(rawCall(func(m, path string, body any, _ time.Duration, _ int64) (any, error) {
			sent = append(sent, decodePayload(t, body))
			if failFirst {
				failFirst = false
				return nil, &api.Unreachable{Reason: "timeout"}
			}
			return map[string]any{
				"session_id":             80,
				"session_secret_outcome": string(apiv3.SessionSecretKept),
			}, nil
		}), fakeMachine{}, nil)
		a.Tools = []contract.Tool{&fakeTool{name: "claude-code"}}
		a.Secrets = store

		sig := contract.Signal{Tool: "claude-code", Key: "conv-retry-kept", Cwd: "/srv/app"}
		if _, err := a.Declare(sig, "app"); err == nil {
			t.Fatal("expected first attempt to fail")
		}
		if _, err := a.Declare(sig, "app"); err != nil {
			t.Fatal(err)
		}
		if len(sent) != 2 || sent[0].SessionSecret != sent[1].SessionSecret ||
			sent[0].PreviousSessionSecret != sent[1].PreviousSessionSecret ||
			sent[0].PreviousSessionSecret.Reveal() != first.Next.Reveal() {
			t.Fatal("retry after lost response did not send the same pair for kept")
		}
		e, ok, _ := store.BySession(80)
		if !ok || e.Current != first.Next || !e.Pending.Empty() {
			t.Fatal("kept outcome did not preserve previous secret and clear pending")
		}
	})
}

func TestDeclarationOlderServerLeavesSessionUnprotected(t *testing.T) {
	for _, tc := range []struct {
		name    string
		outcome string
	}{
		{"missing field (older server)", ""},
		{"explicit none", string(apiv3.SessionSecretNone)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store, _ := newTestSecretStore(t)
			a := NewWelcome(rawCall(func(m, path string, body any, _ time.Duration, _ int64) (any, error) {
				resp := map[string]any{"session_id": 91}
				if tc.outcome != "" {
					resp["session_secret_outcome"] = tc.outcome
				}
				return resp, nil
			}), fakeMachine{}, nil)
			a.Tools = []contract.Tool{&fakeTool{name: "claude-code"}}
			a.Secrets = store

			sig := contract.Signal{Tool: "claude-code", Key: "conv-old", Cwd: "/srv/app"}
			if _, err := a.Declare(sig, "app"); err != nil {
				t.Fatal(err)
			}
			if _, ok, _ := store.BySession(91); ok {
				t.Fatal("unprotected session should not be bound by session ID")
			}
			e, ok, _ := store.ByKey("claude-code", "conv-old")
			if !ok || !e.Current.Empty() || !e.Pending.Empty() {
				t.Fatal("older server did not abandon pending secret")
			}
		})
	}
}

func TestDeclarationDuringUpdateTrialProtectsNothing(t *testing.T) {
	store, _ := newTestSecretStore(t)
	onTrial := true
	var sent []DeclarationPayload
	a := NewWelcome(rawCall(func(m, path string, body any, _ time.Duration, _ int64) (any, error) {
		sent = append(sent, decodePayload(t, body))
		return map[string]any{
			"session_id":             101,
			"session_secret_outcome": string(apiv3.SessionSecretNone),
		}, nil
	}), fakeMachine{}, nil)
	a.Tools = []contract.Tool{&fakeTool{name: "claude-code"}}
	a.Secrets = store
	a.UpdateOnTrial = func() bool { return onTrial }

	sig := contract.Signal{Tool: "claude-code", Key: "conv-trial", Cwd: "/srv/app"}
	if _, err := a.Declare(sig, "app"); err != nil {
		t.Fatal(err)
	}
	if len(sent) != 1 || sent[0].SessionSecret != "" || sent[0].PreviousSessionSecret != "" {
		t.Fatal("declaration during update trial sent a secret")
	}
	if _, ok, _ := store.ByKey("claude-code", "conv-trial"); ok {
		t.Fatal("declaration during update trial created a secrets entry")
	}

	onTrial = false
	if _, err := a.Declare(sig, "app"); err != nil {
		t.Fatal(err)
	}
	if len(sent) != 2 || sent[1].SessionSecret == "" {
		t.Fatal("declaration after update trial did not send a secret")
	}
}

func TestDeclarationUnreadableSecretsFileContinuesAndLogsWithoutSecret(t *testing.T) {
	store, path := newTestSecretStore(t)
	p, _ := store.Prepare("claude-code", "seed")
	if err := os.WriteFile(path, []byte(`{"version":1,"broken":"`+p.Next.Reveal()), 0o600); err != nil {
		t.Fatal(err)
	}
	var logs []string
	var got DeclarationPayload
	a := NewWelcome(rawCall(func(m, path string, body any, _ time.Duration, _ int64) (any, error) {
		got = decodePayload(t, body)
		return map[string]any{"session_id": 111}, nil
	}), fakeMachine{}, nil)
	a.Tools = []contract.Tool{&fakeTool{name: "claude-code"}}
	a.Secrets = store
	a.Journal = func(m string) { logs = append(logs, m) }

	if _, err := a.Declare(contract.Signal{Tool: "claude-code", Key: "conv-err", Cwd: "/srv/app"}, "app"); err != nil {
		t.Fatalf("declaration failed on unreadable store: %v", err)
	}
	if got.SessionSecret != "" || got.PreviousSessionSecret != "" {
		t.Fatal("expected no secret on unreadable store")
	}
	if len(logs) == 0 {
		t.Fatal("expected log line for unreadable secrets file")
	}
	for _, l := range logs {
		if strings.Contains(l, p.Next.Reveal()) || strings.Contains(l, "broken") {
			t.Fatalf("log leaked secrets file content: %s", l)
		}
	}
}

func TestDeclarationPayloadRedactsSecretsWhenFormatted(t *testing.T) {
	store, _ := newTestSecretStore(t)
	p1, _ := store.Prepare("claude-code", "k1")
	_ = store.Confirm("claude-code", "k1", 1)
	p2, _ := store.Prepare("claude-code", "k1")
	payload := DeclarationBody(contract.Signal{Tool: "claude-code", Key: "k1", Cwd: "/srv/app"}, "app", contract.System{}, nil).WithSecrets(p2)
	s := fmt.Sprintf("%v %+v %#v", payload, payload, payload)
	if strings.Contains(s, p1.Next.Reveal()) || strings.Contains(s, p2.Next.Reveal()) {
		t.Fatalf("formatted payload leaked secret: %s", s)
	}
}

func TestStartEnvIncludesSessionProofWhenPresentAndOmitsWhenAbsent(t *testing.T) {
	for _, tc := range []struct {
		name      string
		withStore bool
		onTrial   bool
		outcome   string
		wantProof bool
	}{
		{"adopted", true, false, string(apiv3.SessionSecretAdopted), true},
		{"none_keeps_entry_proof", true, false, string(apiv3.SessionSecretNone), true},
		{"on_trial_no_entry", true, true, string(apiv3.SessionSecretNone), false},
		{"no_store", false, false, string(apiv3.SessionSecretNone), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store, _ := newTestSecretStore(t)
			var logs []string
			a := NewWelcome(rawCall(func(m, path string, body any, _ time.Duration, _ int64) (any, error) {
				if strings.HasSuffix(path, "/welcome") {
					return map[string]any{"text": "Welcome"}, nil
				}
				return map[string]any{
					"session_id":             61,
					"code":                   "dalor",
					"session_secret_outcome": tc.outcome,
				}, nil
			}), fakeMachine{parents: map[int]int{999: 4242}}, nil)
			a.Tools = []contract.Tool{&fakeTool{name: "claude-code"}}
			a.Root = func(string) string { return "/srv/app" }
			a.Journal = func(m string) { logs = append(logs, m) }
			if tc.withStore {
				a.Secrets = store
			}
			a.UpdateOnTrial = func() bool { return tc.onTrial }

			raw := a.Start(map[string]any{
				"outil":  "claude-code",
				"cle":    "conv-proof-1",
				"cwd":    "/srv/app",
				"pid":    4242,
				"source": "startup",
			}, 999, true)

			var reply struct {
				Output string            `json:"output"`
				Env    map[string]string `json:"env"`
			}
			if err := json.Unmarshal(raw, &reply); err != nil {
				t.Fatal(err)
			}
			if reply.Env["ODEA_SESSION_ID"] != "61" || reply.Env["ODEA_SESSION_CODE"] != "dalor" {
				t.Fatalf("env missing identity: %v", reply.Env)
			}
			gotProof, hasProof := reply.Env["ODEA_SESSION_PROOF"]
			if !tc.wantProof {
				if hasProof {
					t.Fatalf("unexpected ODEA_SESSION_PROOF in env: %v", reply.Env)
				}
				return
			}
			entry, ok, err := store.ByKey("claude-code", "conv-proof-1")
			if err != nil || !ok || entry.Proof.Empty() {
				t.Fatalf("missing proof in store: ok=%v err=%v", ok, err)
			}
			if !hasProof || gotProof != entry.Proof.Reveal() {
				t.Fatalf("ODEA_SESSION_PROOF = %q (present=%v), want stored proof", gotProof, hasProof)
			}
			if strings.Contains(reply.Output, gotProof) {
				t.Fatalf("welcome output leaked proof: %s", reply.Output)
			}
			for _, l := range logs {
				if strings.Contains(l, gotProof) {
					t.Fatalf("journal leaked proof: %s", l)
				}
			}
		})
	}
}

type shellLinkTestTool struct {
	fakeTool
	link contract.ShellLink
}

func (o *shellLinkTestTool) ShellLink() contract.ShellLink { return o.link }

func TestShellLinkControlsSessionProofAndSecretPreparation(t *testing.T) {
	t.Run("tool_variable_omits_start_env_proof", func(t *testing.T) {
		store, _ := newTestSecretStore(t)
		welcome := NewWelcome(rawCall(func(m, path string, body any, _ time.Duration, _ int64) (any, error) {
			if strings.HasSuffix(path, "/welcome") {
				return map[string]any{"text": "Welcome"}, nil
			}
			return map[string]any{
				"session_id":             61,
				"code":                   "dalor",
				"session_secret_outcome": string(apiv3.SessionSecretAdopted),
			}, nil
		}), fakeMachine{parents: map[int]int{999: 4242}}, nil)
		welcome.Tools = []contract.Tool{&shellLinkTestTool{fakeTool: fakeTool{name: "codex"}, link: contract.ShellLinkToolVariable}}
		welcome.Root = func(string) string { return "/srv/app" }
		welcome.Secrets = store

		raw := welcome.Start(map[string]any{
			"outil": "codex", "cle": "thread-1", "cwd": "/srv/app", "pid": 4242, "source": "startup",
		}, 999, true)
		var reply struct {
			Env map[string]string `json:"env"`
		}
		if err := json.Unmarshal(raw, &reply); err != nil {
			t.Fatal(err)
		}
		if _, hasProof := reply.Env["ODEA_SESSION_PROOF"]; hasProof {
			t.Fatalf("ShellLinkToolVariable tool received ODEA_SESSION_PROOF in start env: %v", reply.Env)
		}
	})

	t.Run("none_skips_secret_preparation", func(t *testing.T) {
		store, _ := newTestSecretStore(t)
		var sent []DeclarationPayload
		welcome := NewWelcome(rawCall(func(m, path string, body any, _ time.Duration, _ int64) (any, error) {
			sent = append(sent, decodePayload(t, body))
			return map[string]any{"session_id": 62, "session_secret_outcome": string(apiv3.SessionSecretNone)}, nil
		}), fakeMachine{}, nil)
		welcome.Tools = []contract.Tool{&shellLinkTestTool{fakeTool: fakeTool{name: "cursor-ide"}, link: contract.ShellLinkNone}}
		welcome.Secrets = store

		if _, err := welcome.Declare(contract.Signal{Tool: "cursor-ide", Key: "conv-1", Cwd: "/srv/app"}, "app"); err != nil {
			t.Fatal(err)
		}
		if len(sent) != 1 || sent[0].SessionSecret != "" || sent[0].PreviousSessionSecret != "" {
			t.Fatalf("ShellLinkNone tool sent session secret: %+v", sent)
		}
		if _, ok, _ := store.ByKey("cursor-ide", "conv-1"); ok {
			t.Fatal("ShellLinkNone tool created a secrets entry")
		}
	})
}

func TestSessionNumberGivenAgainDesignatesTheNewConversation(t *testing.T) {
	for _, outcome := range []apiv3.SessionSecretOutcome{apiv3.SessionSecretAdopted, apiv3.SessionSecretNone} {
		t.Run(string(outcome), func(t *testing.T) {
			store, _ := newTestSecretStore(t)
			answer := apiv3.SessionSecretAdopted
			a := NewWelcome(rawCall(func(string, string, any, time.Duration, int64) (any, error) {
				return map[string]any{"session_id": 61, "session_secret_outcome": string(answer)}, nil
			}), fakeMachine{}, nil)
			a.Tools = []contract.Tool{&fakeTool{name: "claude-code"}}
			a.Secrets = store

			if _, err := a.Declare(contract.Signal{Tool: "claude-code", Key: "before-restore"}, "app"); err != nil {
				t.Fatal(err)
			}
			old, _, _ := store.ByKey("claude-code", "before-restore")
			answer = outcome
			if _, err := a.Declare(contract.Signal{Tool: "claude-code", Key: "after-restore"}, "app"); err != nil {
				t.Fatal(err)
			}
			fresh, _, _ := store.ByKey("claude-code", "after-restore")

			got, found, err := store.BySession(61)
			if err != nil {
				t.Fatal(err)
			}
			if outcome == apiv3.SessionSecretAdopted && (!found || got.Current != fresh.Current) {
				t.Fatal("the session number does not designate the new secret")
			}
			if outcome == apiv3.SessionSecretNone && found {
				t.Fatal("an unprotected session still carries another conversation's secret")
			}
			if proof, _, _ := store.Proof("", "", 61); proof == old.Proof {
				t.Fatal("the session number still gives another conversation's proof")
			}
			kept, ok, _ := store.ByKey("claude-code", "before-restore")
			if !ok || kept.Current != old.Current || kept.Proof != old.Proof {
				t.Fatal("the earlier conversation lost what resumes it")
			}
		})
	}
}
