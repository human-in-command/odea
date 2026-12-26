package mcpconf

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
)

// RunHelper executes a headersHelper command through the platform shell (`bash -c`, or `cmd /S /C` on Windows) with a short
// timeout and bounded stdout. The returned error never includes stdout or
// stderr because they may contain secrets.
func RunHelper(folder, helper string) (map[string]string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), HelperTimeout)
	defer cancel()
	cmd := helperCommand(ctx, helper)
	cmd.Dir = folder
	cmd.Stderr = io.Discard
	var output bound
	output.n = MaxHelperOutput
	cmd.Stdout = &output
	err := cmd.Run()
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return nil, errors.New("timeout")
	}
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return nil, fmt.Errorf("exit code %d", ee.ExitCode())
		}
		return nil, errors.New("failed to start")
	}
	if output.excess {
		return nil, errors.New("output too large")
	}
	trimmed := bytes.TrimSpace(output.b.Bytes())
	var raw map[string]json.RawMessage
	if json.Unmarshal(trimmed, &raw) != nil || raw == nil {
		return nil, errors.New("non-JSON output")
	}
	out := make(map[string]string, len(raw))
	for k, v := range raw {
		var s string
		if json.Unmarshal(v, &s) != nil {
			return nil, errors.New("output is not a headers object")
		}
		out[k] = s
	}
	return out, nil
}

type bound struct {
	n      int
	b      bytes.Buffer
	excess bool
}

func (w *bound) Write(chunk []byte) (int, error) {
	total := len(chunk)
	if w.b.Len() >= w.n {
		w.excess = true
		return total, nil
	}
	if len(chunk) > w.n-w.b.Len() {
		w.excess = true
		chunk = chunk[:w.n-w.b.Len()]
	}
	_, _ = w.b.Write(chunk)
	return total, nil
}
