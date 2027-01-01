package dsh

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
	agent, _ := newTestAgent(t)
	agent.WireAccountProvider("deepseek")
	agent.readRoutes = func() map[string]bool { return map[string]bool{"deepseek": true} }
	repo := filepath.Join(agent.Home, "repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	var handed testturn.Log
	orig := agent.LaunchFile
	agent.LaunchFile = func(argv []string, folder string, env []string, input, output, errs string) (currentTurn, error) {
		handed.Record(argv, input)
		return orig(argv, folder, env, input, output, errs)
	}
	session, err := agent.Launch(contract.Launch{
		Folder:      repo,
		Env:         map[string]string{"DEEPSEEK_API_KEY": "k"},
		Instruction: testturn.Launch,
	})
	if err != nil {
		t.Fatalf("Launch: %v", err)
	}
	agent.Mu.Lock()
	c := agent.Convs[session.SessionKey]
	agent.Mu.Unlock()
	<-c.FirstDone
	agent.RunBatch(session.SessionKey, []turnspine.Entry{{ID: "m1", Thread: "1", Text: testturn.Resume}})
	handed.Check(t, testturn.Launch, testturn.Resume)
}
