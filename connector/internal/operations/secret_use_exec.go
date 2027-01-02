package operations

import (
	"context"
	"errors"
	"io"
	"os/exec"

	"odea/connector/internal/machine"
)

type execProgramRun struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stdout *cappedBuffer
	stderr *cappedBuffer
	ctx    context.Context
	cancel context.CancelFunc
}

func execProgram(program string, args []string, dir string) (startedProgram, error) {
	ctx, cancel := context.WithTimeout(context.Background(), secretProgramTimeout)
	cmd := exec.CommandContext(ctx, program, args...)
	cmd.Dir = dir
	cmd.Env = machine.StripServerSecrets(cmd.Environ())
	stdin, err := cmd.StdinPipe()
	if err != nil {
		cancel()
		return nil, err
	}
	run := &execProgramRun{
		cmd:    cmd,
		stdin:  stdin,
		stdout: &cappedBuffer{limit: secretProgramOutputMax},
		stderr: &cappedBuffer{limit: secretProgramOutputMax},
		ctx:    ctx,
		cancel: cancel,
	}
	cmd.Stdout, cmd.Stderr = run.stdout, run.stderr
	if err := cmd.Start(); err != nil {
		cancel()
		return nil, err
	}
	return run, nil
}

func (r *execProgramRun) deliver(value string) error {
	_, err := io.WriteString(r.stdin, value)
	_ = r.stdin.Close()
	return err
}

func (r *execProgramRun) abort() {
	_ = r.cmd.Process.Kill()
	_ = r.cmd.Wait()
	r.cancel()
}

func (r *execProgramRun) finish() programEnd {
	err := r.cmd.Wait()
	timedOut := r.ctx.Err() == context.DeadlineExceeded
	r.cancel()
	var exited *exec.ExitError
	exit, abnormal := 0, false
	if err != nil {
		if errors.As(err, &exited) && exited.ExitCode() >= 0 {
			exit = exited.ExitCode()
		} else {
			abnormal = true
		}
	}
	exit, status := programStatus(timedOut, exit, abnormal)
	return programEnd{exit: exit, status: status, stdout: r.stdout, stderr: r.stderr}
}
