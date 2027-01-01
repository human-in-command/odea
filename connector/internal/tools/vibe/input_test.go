package vibe

import (
	"os"
	"path/filepath"
	"testing"

	"odea/connector/internal/config"
	"odea/connector/internal/contract"
	"odea/connector/internal/testturn"
	"odea/connector/internal/tools/turnspine"
)

func TestLaunchAndResumeHandTextOver(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	repo := filepath.Join(tmp, "repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(tmp, "vibe")
	if err := os.WriteFile(bin, []byte("vibe"), 0o600); err != nil {
		t.Fatal(err)
	}
	agent := &Agent{
		conf:        &config.ToolConfig{},
		goos:        "linux",
		home:        filepath.Join(tmp, "home"),
		fileState:   filepath.Join(tmp, "vibe.json"),
		turnsFolder: filepath.Join(tmp, "tours"),
		gitRoot:     func(string) string { return repo },
		workRoot:    func(string) string { return repo },
		candidates:  func() []string { return []string{bin} },
		readCaps:    func(string) cliCaps { return cliCaps{OutputDir: true, ModelFlag: true, ThinkingFlag: true} },
		getenv:      func(string) string { return "" },
		trust:       func(string) bool { return true },
		checked:     func(string) bool { return true },
		declare: func(sig contract.Signal) (contract.Declared, error) {
			return contract.Declared{SessionID: 42, Code: "demo", Welcome: "Welcome to Odea"}, nil
		},
		convs: map[string]*conversation{},
		byJob: map[string]*conversation{},
	}
	var handed testturn.Log
	agent.launchFile = func(argv []string, _ string, _ []string, input, _, _ string) (currentTurn, error) {
		handed.Record(argv, input)
		done := make(chan struct{})
		close(done)
		return &fakeTurn{done: done, output: streamOK}, nil
	}
	session, err := agent.Launch(contract.Launch{Binary: bin, Folder: repo, Instruction: testturn.Launch})
	if err != nil {
		t.Fatalf("Launch: %v", err)
	}
	agent.jobs.Wait()
	agent.mu.Lock()
	c := agent.convs[session.SessionKey]
	c.Conversation = "621d925a-aec2-4cfe-89d7-0eb286c7fa16"
	agent.mu.Unlock()
	agent.runBatch(session.SessionKey, []turnspine.Entry{{ID: "m1", Thread: "1", Text: testturn.Resume}})
	handed.Check(t, testturn.Launch, testturn.Resume)
}
