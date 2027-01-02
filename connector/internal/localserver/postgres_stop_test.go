package localserver

import (
	"context"
	"errors"
	"os"
	"slices"
	"testing"
	"time"
)

type stopModeRunner struct {
	alive    map[int]bool
	stopsOn  string
	modes    []string
	deadline time.Duration
}

func (r *stopModeRunner) Run(ctx context.Context, _ string, args []string, _ []string, _ string) (string, error) {
	mode := args[slices.Index(args, "-m")+1]
	r.modes = append(r.modes, mode)
	if limit, ok := ctx.Deadline(); ok {
		r.deadline = time.Until(limit)
	}
	if mode != r.stopsOn {
		return "server does not shut down", errors.New("exit status 1")
	}
	delete(r.alive, 4242)
	return "", nil
}

func TestPostgresStopEscalatesOnlyAsFarAsNeeded(t *testing.T) {
	cases := []struct {
		name    string
		stopsOn string
		modes   []string
		killed  []int
	}{
		{"fast is enough", "fast", []string{"fast"}, nil},
		{"immediate after a failed fast", "immediate", []string{"fast", "immediate"}, nil},
		{"kill after both failed", "", []string{"fast", "immediate"}, []int{4242}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			layout := NewLayout(DefaultRootDir(t.TempDir()), "linux")
			if err := os.MkdirAll(layout.PGDataDir, 0o700); err != nil {
				t.Fatalf("mkdir pgdata: %v", err)
			}
			if err := writePIDFile(postmasterPIDPath(layout), 4242); err != nil {
				t.Fatalf("write postmaster.pid: %v", err)
			}
			alive := map[int]bool{4242: true}
			runner := &stopModeRunner{alive: alive, stopsOn: tc.stopsOn}
			procs := &fakeProcessController{alive: alive}
			waits := 0
			sup := Supervisor{Layout: layout, Deps: Dependencies{
				Runner: runner, Processes: procs,
				WaitStep: func(context.Context, time.Duration) error { waits++; return nil },
			}}
			if err := sup.shutdownPostgres(sup.postgresController()); err != nil {
				t.Fatalf("shutdownPostgres: %v", err)
			}
			if !slices.Equal(runner.modes, tc.modes) || !slices.Equal(procs.killed, tc.killed) {
				t.Fatalf("modes=%v killed=%v, want %v and %v", runner.modes, procs.killed, tc.modes, tc.killed)
			}
			if waits != 0 {
				t.Fatalf("waited %d times although pg_ctl had already waited", waits)
			}
			if runner.deadline < 30*time.Second {
				t.Fatalf("only %s left for pg_ctl, want room for fast and immediate", runner.deadline)
			}
		})
	}
}
