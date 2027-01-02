package localserver

import (
	"context"
	"io"
	"os"
	"os/exec"
	"strings"
)

type CommandRunner interface {
	Run(ctx context.Context, name string, args []string, env []string, stdin string) (string, error)
}

const maxCommandOutputBytes = 64 << 10

type osCommandRunner struct {
	tmpDir string
}

func NewCommandRunner(tmpDir string) CommandRunner {
	return osCommandRunner{tmpDir: tmpDir}
}

func (r osCommandRunner) Run(ctx context.Context, name string, args []string, env []string, stdin string) (string, error) {
	if err := os.MkdirAll(r.tmpDir, 0o700); err != nil {
		return "", err
	}
	outFile, err := os.CreateTemp(r.tmpDir, "cmd-*.out")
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
	tail := readOutputTail(outFile)
	_ = outFile.Close()
	return tail, runErr
}

func readOutputTail(outFile *os.File) string {
	info, err := outFile.Stat()
	if err != nil {
		return ""
	}
	start := max(0, info.Size()-maxCommandOutputBytes)
	raw, _ := io.ReadAll(io.NewSectionReader(outFile, start, maxCommandOutputBytes))
	return strings.TrimSpace(strings.ToValidUTF8(string(raw), ""))
}
