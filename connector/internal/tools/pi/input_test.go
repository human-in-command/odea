package pi

import (
	"path/filepath"
	"testing"

	"odea/connector/internal/contract"
	"odea/connector/internal/testturn"
	"odea/connector/internal/tools/turnspine"
)

func TestLaunchAndResumeHandTextOver(t *testing.T) {
	for _, goos := range []string{"linux", "windows"} {
		t.Run(goos, func(t *testing.T) { handTextOver(t, goos) })
	}
}

func handTextOver(t *testing.T, goos string) {
	t.Parallel()
	agent, _ := newTestAgent(t)
	agent.Goos = goos
	agent.readAuth = func() map[string]bool { return map[string]bool{"ep0": true} }
	repo := filepath.Join(agent.Home, "repo")
	var handed testturn.Log
	orig := agent.LaunchFile
	agent.LaunchFile = func(argv []string, folder string, env []string, input, output, errs string) (currentTurn, error) {
		handed.Record(argv, input)
		return orig(argv, folder, env, input, output, errs)
	}
	launched, err := agent.Launch(contract.Launch{
		Folder:      repo,
		Provider:    "local",
		Model:       "ep0/demo-7b",
		Instruction: testturn.Launch,
	})
	if err != nil {
		t.Fatalf("Launch: %v", err)
	}
	agent.Mu.Lock()
	c := agent.Convs[launched.SessionKey]
	agent.Mu.Unlock()
	<-c.FirstDone
	agent.RunBatch(launched.SessionKey, []turnspine.Entry{{ID: "m1", Thread: "1", Text: testturn.Resume}})
	handed.Check(t, testturn.Launch, testturn.Resume)
}
