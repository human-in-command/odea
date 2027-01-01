package pi

// Reads Pi's `get_available_models` response on stdout, then closes stdin (orderly shutdown).
// Only this command is used over RPC; the turns are `--mode json` processes.

import (
	"bufio"
	"context"
	"os/exec"
	"strings"
	"time"
)

func queryAvailableModels(bin string, env []string) ([]verboseModel, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "--mode", "rpc", "--no-session", "--no-approve")
	cmd.Env = env
	hideWindow(cmd)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	cmd.Stderr = nil
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	go func() {
		_, _ = stdin.Write([]byte(`{"id":"odea-q","type":"get_available_models"}` + "\n"))
		_ = stdin.Close()
	}()
	sc := bufio.NewScanner(stdout)
	sc.Buffer(make([]byte, 1<<20), 16<<20)
	var models []verboseModel
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if !strings.HasPrefix(line, "{") {
			continue
		}
		if !strings.Contains(line, `"odea-q"`) {
			continue
		}
		m, err := ParseModelsRecord([]byte(line))
		if err != nil {
			_ = cmd.Wait()
			return nil, err
		}
		models = m
		break
	}
	_ = cmd.Wait()
	if ctx.Err() == context.DeadlineExceeded {
		return nil, ctx.Err()
	}
	if models == nil {
		return nil, nil
	}
	return models, nil
}
