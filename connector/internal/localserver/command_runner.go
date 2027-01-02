package localserver

import (
	"context"
	"os"
	"os/exec"
	"strings"
)

type CommandRunner interface {
	Run(ctx context.Context, name string, args []string, env []string, stdin string) (string, error)
}

type osCommandRunner struct{}

func NewCommandRunner() CommandRunner {
	return osCommandRunner{}
}

func (osCommandRunner) Run(ctx context.Context, name string, args []string, env []string, stdin string) (string, error) {
	outFile, err := os.CreateTemp("", "odea-localserver-cmd-*.out")
	if err != nil {
		return "", err
	}
	outPath := outFile.Name()
	defer func() { _ = os.Remove(outPath) }()

	cmd := exec.CommandContext(ctx, name, args...)
	hideCommandWindow(cmd)
	if len(env) > 0 {
		cmd.Env = env
	}
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	cmd.Stdout = outFile
	cmd.Stderr = outFile

	runErr := cmd.Run()
	_ = outFile.Close()
	raw, _ := os.ReadFile(outPath)
	return strings.TrimSpace(string(raw)), runErr
}
