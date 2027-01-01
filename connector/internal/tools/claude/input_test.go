package claude

import (
	"path/filepath"
	"testing"
	"time"

	"odea/connector/internal/contract"
	"odea/connector/internal/testturn"
)

func TestLaunchAndResumeHandTextOver(t *testing.T) {
	b, cli, _ := bgBench(t)
	trialCheckedRepo(b.c)
	writeConfig(t, configBefore)
	var handed testturn.Log
	b.c.runCmd = func(cmd []string, folder string, env []string, input string, limit time.Duration) (int, string, string, error) {
		if input != "" {
			handed.Record(cmd, input)
		}
		return cli.execute(cmd, folder, env, input, limit)
	}
	start := b.c.start
	b.c.start = func(cmd []string, folder string, env []string, input, output, errs string) (int, error) {
		handed.Record(cmd, input)
		return start(cmd, folder, env, input, output, errs)
	}
	if _, err := b.c.Launch(contract.Launch{Folder: t.TempDir(), Permission: "bypassPermissions", Name: "agora-9-x",
		Instruction: testturn.Launch, Binary: "/x/claude"}); err != nil {
		t.Fatal(err)
	}
	b.c.resumeInBackground(bgKey, wakeSettings{id: bgJob, bin: "/x/claude", mode: "default", name: "n"}, testturn.Resume)
	b.c.lmu.Lock()
	launched := b.c.byKey(bgKey)
	b.c.lmu.Unlock()
	if _, err := b.c.resumeTurn(launched, ResumeCommand("/x/claude", bgKey, "default"), t.TempDir(), testturn.Resume); err != nil {
		t.Fatal(err)
	}
	handed.Check(t, testturn.Launch, testturn.Resume, testturn.Resume)
	if left, _ := filepath.Glob(filepath.Join(b.c.stateDir, outputsFolder, "*.prompt")); len(left) != 0 {
		t.Fatalf("files left: %q", left)
	}
}
