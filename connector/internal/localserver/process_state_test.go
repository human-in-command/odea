package localserver

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"odea/connector/internal/contract"
)

type fakeProcessReader struct {
	aliveAnswers []bool
	aliveErr     error
	argv         []string
	argvErr      error
}

func (r *fakeProcessReader) ProcessAlive(int, string) (bool, error) {
	answer := r.aliveAnswers[0]
	if len(r.aliveAnswers) > 1 {
		r.aliveAnswers = r.aliveAnswers[1:]
	}
	return answer, r.aliveErr
}

func (r *fakeProcessReader) CommandLine(int) ([]string, error) { return r.argv, r.argvErr }

func TestReadProcessStateNeverClaimsAnUnreadableProcess(t *testing.T) {
	running := []bool{true}
	cases := []struct {
		name string
		host fakeProcessReader
		want processState
	}{
		{"our postmaster", fakeProcessReader{aliveAnswers: running, argv: []string{"/opt/pg/bin/postgres", "-D", "/data"}}, processOurs},
		{"another program", fakeProcessReader{aliveAnswers: running, argv: []string{"/usr/bin/vim"}}, processGone},
		{"dead process", fakeProcessReader{aliveAnswers: []bool{false}}, processGone},
		{"empty argv", fakeProcessReader{aliveAnswers: running}, processUnidentified},
		{"command line read error", fakeProcessReader{aliveAnswers: running, argvErr: errors.New("access denied")}, processUnidentified},
		{"liveness read error", fakeProcessReader{aliveAnswers: running, aliveErr: errors.New("access denied")}, processUnidentified},
		{"process that ends during the read", fakeProcessReader{aliveAnswers: []bool{true, false}}, processGone},
		{"platform without command lines", fakeProcessReader{aliveAnswers: running, argvErr: contract.NotSupported("command line of a process")}, processOurs},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := readProcessState(&tc.host, 4242, postgresIdentity); got != tc.want {
				t.Fatalf("state = %d, want %d", got, tc.want)
			}
		})
	}
}

func TestUnidentifiedProcessesAreLeftUntouched(t *testing.T) {
	root := DefaultRootDir(t.TempDir())
	layout := NewLayout(root, "linux")
	for _, dir := range []string{layout.RunDir, layout.PGDataDir} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
	}
	postmasterPath := filepath.Join(layout.PGDataDir, "postmaster.pid")
	recorded := map[string]int{postmasterPath: 4242, layout.ServerPIDPath: 9002, layout.SupervisorPIDPath: 9001}
	alive := map[int]bool{}
	for path, pid := range recorded {
		if err := writePIDFile(path, pid); err != nil {
			t.Fatalf("write %s: %v", path, err)
		}
		alive[pid] = true
	}
	procs := &fakeProcessController{alive: alive, unidentified: map[int]bool{4242: true, 9001: true, 9002: true}}
	runner := &fakeCommandRunner{pgDir: layout.PGDataDir, alive: alive}
	mgr := NewManager(Dependencies{
		GOOS: "linux", GOARCH: "amd64", RootDir: root, Runner: runner, Ports: fakePortChecker{},
		Service: &fakeServiceController{}, Processes: procs,
		WaitStep: func(_ context.Context, _ time.Duration) error { return nil },
	})

	if running, pid := mgr.postgresController().IsRunning(layout); !running || pid != 4242 {
		t.Fatalf("IsRunning = %v, %d: the supervisor would start a second PostgreSQL", running, pid)
	}
	if err := mgr.postgresController().Start(context.Background(), layout, ServerConfig{}); err == nil {
		t.Fatal("expected PostgreSQL start to be refused")
	}
	if err := mgr.Stop(context.Background(), io.Discard); err == nil {
		t.Fatal("expected Stop to report the processes it left running")
	}
	if err := mgr.Uninstall(context.Background(), UninstallOptions{Purge: true, Output: io.Discard}); err == nil {
		t.Fatal("expected uninstall --purge to be refused")
	}

	if len(runner.calls) != 0 || len(procs.killed) != 0 || len(procs.serverStopSignals) != 0 || len(procs.supStopSignals) != 0 {
		t.Fatalf("an unidentified process was signalled: calls=%v killed=%v server=%v supervisor=%v",
			runner.calls, procs.killed, procs.serverStopSignals, procs.supStopSignals)
	}
	for path, pid := range recorded {
		if got := readPIDFile(path); got != pid {
			t.Fatalf("%s holds %d, want %d kept", path, got, pid)
		}
	}
}
