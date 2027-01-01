package cursor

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
	tmp := t.TempDir()
	repo := filepath.Join(tmp, "repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(tmp, "cursor-agent")
	if err := os.WriteFile(bin, []byte("cursor-agent"), 0o600); err != nil {
		t.Fatal(err)
	}
	agent := NewAgent(&fakeMachine{name: "linux"}, nil, nil)
	agent.Home = tmp
	agent.attachments = tmp
	agent.cursorFolder = filepath.Join(tmp, "cursor-home", ".cursor")
	agent.FileState = filepath.Join(tmp, "state.json")
	agent.TurnsFolder = filepath.Join(tmp, "turns")
	agent.Convs, agent.ByJob = map[string]*conversation{}, map[string]*conversation{}
	agent.Candidates = func() []string { return []string{bin} }
	agent.GitRoot = func(string) string { return repo }
	agent.WorkRoot = func(string) string { return repo }
	agent.Trust = func(string) bool { return true }
	agent.Checked = func(string) bool { return true }
	agent.OffService = nil
	agent.Declare = func(sig contract.Signal) (contract.Declared, error) {
		return contract.Declared{SessionID: 42, Code: "demo", Welcome: "Welcome"}, nil
	}
	agent.LaunchFile = nil
	var handed testturn.Log
	agent.Start = func(argv []string, _ string, _ []string, input string) (currentTurn, error) {
		handed.Record(argv, input)
		return newFakeTurn(pongResult, nil, ""), nil
	}
	session, err := agent.Launch(contract.Launch{Binary: bin, Folder: repo, Instruction: testturn.Launch})
	if err != nil {
		t.Fatalf("Launch: %v", err)
	}
	agent.Jobs.Wait()
	agent.Mu.Lock()
	c := agent.Convs[session.SessionKey]
	c.Conversation = agentKey
	agent.Mu.Unlock()
	agent.RunBatch(session.SessionKey, []turnspine.Entry{{ID: "m1", Thread: "1", Text: testturn.Resume}})
	handed.Check(t, testturn.Launch, testturn.Resume)
}
