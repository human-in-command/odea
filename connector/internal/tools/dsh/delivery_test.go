package dsh

import (
	"path/filepath"
	"strings"
	"testing"

	"odea/connector/internal/tools/turnspine"
)

// The launch must run with the environment the guards checked, for every account: #951
// let a second turn get the local address back, with the key sent there.
func TestRunBatchSecondTurnRunsTheCheckedEnv(t *testing.T) {
	t.Parallel()
	id := "session-11111111-2222-4333-8444-555555555555"

	run := func(t *testing.T, account string) ([]string, []string) {
		t.Helper()
		a, _ := newTestAgent(t)
		a.WireAccountProvider(account)
		a.Conf.Env = map[string]string{
			"DEEPSEEK_BASE_URL": "http://local-endpoint/v1",
			"DEEPSEEK_API_KEY":  "set",
		}
		key := "dsh-1766000000-21"
		repo := filepath.Join(a.Home, "repo")
		c := testConv(key, repo)
		c.SessionID = id
		a.retain(c)
		var gotArgv, gotEnv []string
		a.LaunchFile = func(argv []string, folder string, env []string, input, output, errs string) (currentTurn, error) {
			gotArgv = append([]string(nil), argv...)
			gotEnv = append([]string(nil), env...)
			return newFakeTurn(loadFixture(t, "turn_resume.jsonl")), nil
		}
		if got := a.RunBatch(key, []turnspine.Entry{{ID: "m1", Thread: "42", Text: "hello"}}); got.Outcome != turnspine.TurnEntered {
			t.Fatalf("account %s: RunBatch = %+v, want TurnEntered", account, got)
		}
		return gotArgv, gotEnv
	}

	argv, env := run(t, "local")
	if !strings.Contains(strings.Join(argv, " "), "--session-id "+id) {
		t.Fatalf("local: the second turn must resume with --session-id %s: %v", id, argv)
	}
	if envValue(env, "DEEPSEEK_BASE_URL") != "http://local-endpoint/v1" {
		t.Fatalf("local: the checked env (local address kept) is what must run: %v", env)
	}

	argv, env = run(t, "deepseek-official")
	if !strings.Contains(strings.Join(argv, " "), "--session-id "+id) {
		t.Fatalf("deepseek-official: the second turn must resume with --session-id %s: %v", id, argv)
	}
	// The local address is stripped for deepseek-official: its key goes to the DeepSeek API,
	// never to the local endpoint.
	if envValue(env, "DEEPSEEK_BASE_URL") != "" {
		t.Fatalf("deepseek-official: DEEPSEEK_BASE_URL must not reach the launched process: %v", env)
	}
	if envValue(env, "DEEPSEEK_API_KEY") == "" {
		t.Fatalf("deepseek-official: its own key must stay in the launch env: %v", env)
	}
}
