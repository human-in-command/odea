package grok

import (
	"os"
	"path/filepath"
	"testing"

	"odea/connector/internal/contract"
	"odea/connector/internal/testturn"
	"odea/connector/internal/tools/turnspine"
)

func TestLaunchAndResumeHandTextOver(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	repo := filepath.Join(dir, "repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(dir, "grok")
	if err := os.WriteFile(bin, []byte("grok"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, ".grok"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".grok", "config.toml"), []byte(hardenedConfigTOML), 0o600); err != nil {
		t.Fatal(err)
	}
	agent := newTestAgent()
	agent.Home = dir
	agent.TurnsFolder = filepath.Join(dir, "turns")
	agent.FileState = filepath.Join(dir, "grok.json")
	agent.Candidates = func() []string { return []string{bin} }
	agent.GitRoot = func(string) string { return repo }
	agent.WorkRoot = func(string) string { return repo }
	agent.Trust = func(string) bool { return true }
	agent.Checked = func(string) bool { return true }
	agent.OffService = nil
	agent.Declare = func(sig contract.Signal) (contract.Declared, error) {
		return contract.Declared{SessionID: 42, Code: "demo", Welcome: "Welcome"}, nil
	}
	var handed testturn.Log
	agent.Start = func(argv []string, _ string, _ []string, input string) (currentTurn, error) {
		handed.Record(argv, input)
		return newFakeTurn(streamOK, "", nil), nil
	}
	session, err := agent.Launch(contract.Launch{Binary: bin, Folder: repo, Instruction: testturn.Launch})
	if err != nil {
		t.Fatalf("Launch: %v", err)
	}
	agent.Jobs.Wait()
	agent.Mu.Lock()
	c := agent.Convs[session.SessionKey]
	c.Conversation = testUUID
	agent.Mu.Unlock()
	turnspine.RunBatch(&agent.Core, session.SessionKey, []turnspine.Entry{{ID: "m1", Thread: "1", Text: testturn.Resume}})
	handed.Check(t, testturn.Launch, testturn.Resume)
}
