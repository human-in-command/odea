package opencode

import (
	"os"
	"path/filepath"
	"testing"

	"odea/connector/internal/contract"
	"odea/connector/internal/testturn"
)

func TestLaunchAndResumeHandTextOver(t *testing.T) {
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
	agent := newTestAgent()
	agent.Home = dir
	agent.TurnsFolder = filepath.Join(dir, "turns")
	agent.FileState = filepath.Join(dir, "opencode.json")
	agent.Trust = func(string) bool { return true }
	agent.Checked = func(string) bool { return true }
	agent.Candidates = func() []string { return []string{bin} }
	agent.OffService = func(cmd []string, _ string) []string { return cmd }
	agent.readModels = func(string, string) (string, error) { return zenVerbose, nil }
	agent.GitRoot = func(string) string { return repo }
	agent.WorkRoot = func(string) string { return repo }
	agent.Declare = func(sig contract.Signal) (contract.Declared, error) {
		return contract.Declared{SessionID: 42, Code: "demo", Welcome: "welcome"}, nil
	}
	var handed testturn.Log
	agent.Start = func(argv []string, _ string, _ []string, input string) (currentTurn, error) {
		handed.Record(argv, input)
		return newFakeTurn(`{"type":"step_finish","sessionID":"ses_fast123456","part":{"reason":"stop","tokens":{"input":1,"output":1}}}`, nil), nil
	}
	session, err := agent.Launch(contract.Launch{
		Binary:      bin,
		Folder:      repo,
		Instruction: testturn.Launch,
		Model:       "opencode/zen-free",
	})
	if err != nil {
		t.Fatalf("Launch: %v", err)
	}
	agent.Jobs.Wait()
	agent.Mu.Lock()
	c := agent.Convs[session.SessionKey]
	c.Conversation = "ses_fast123456"
	agent.Mu.Unlock()
	agent.RunBatch(session.SessionKey, []entry{{ID: "m1", Thread: "1", Text: testturn.Resume}})
	handed.Check(t, testturn.Launch, testturn.Resume)
}
