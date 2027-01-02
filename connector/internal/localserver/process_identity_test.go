package localserver

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestProcessIdentityMatchesOnlyItsOwnProgram(t *testing.T) {
	cases := []struct {
		name     string
		identity processIdentity
		argv     []string
		want     bool
	}{
		{"server on Unix", serverIdentity, []string{"/home/alice/.odea-server/bin/odea-server"}, true},
		{"server on Windows", serverIdentity, []string{`C:\Users\Alice\.odea-server\bin\odea-server.EXE`}, true},
		{"postmaster", postgresIdentity, []string{"/home/alice/.odea-server/pg/bin/postgres", "-D", "/home/alice/.odea-server/pgdata"}, true},
		{"supervisor under any binary name", supervisorIdentity, []string{"/tmp/odea-signed", "server", "run", "--root", "/tmp/r"}, true},
		{"connector service reusing the supervisor pid", supervisorIdentity, []string{"/home/alice/.local/bin/odea", "connector"}, false},
		{"bare command reusing the supervisor pid", supervisorIdentity, []string{"bash"}, false},
		{"editor reusing the postmaster pid", postgresIdentity, []string{"/usr/bin/vim", "postgres"}, false},
		{"empty command line", postgresIdentity, nil, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.identity.matches(tc.argv); got != tc.want {
				t.Fatalf("matches(%v) = %v, want %v", tc.argv, got, tc.want)
			}
		})
	}
}

func TestStateRejectsReusedPID(t *testing.T) {
	procs := NewProcessController()
	if procs.State(os.Getpid(), processIdentity{}) != processOurs {
		t.Fatal("the running test process must be identified")
	}
	if procs.State(os.Getpid(), postgresIdentity) != processGone {
		t.Fatal("the test process must not pass for a postmaster")
	}
}

func TestStalePostmasterPIDReusedByAnotherProcessIsNeverSignalled(t *testing.T) {
	layout := NewLayout(DefaultRootDir(t.TempDir()), "linux")
	if err := layout.EnsureDirectories(); err != nil {
		t.Fatalf("EnsureDirectories: %v", err)
	}
	if err := os.MkdirAll(layout.PGDataDir, 0o700); err != nil {
		t.Fatalf("mkdir pgdata: %v", err)
	}
	pidPath := filepath.Join(layout.PGDataDir, "postmaster.pid")
	if err := os.WriteFile(pidPath, []byte("4242\n"), 0o600); err != nil {
		t.Fatalf("write postmaster.pid: %v", err)
	}
	alive := map[int]bool{4242: true}
	procs := &fakeProcessController{alive: alive, foreign: map[int]bool{4242: true}}
	postgres := PostgresController{Runner: &fakeCommandRunner{pgDir: layout.PGDataDir, alive: alive}, Processes: procs}

	if running, _ := postgres.IsRunning(layout); running {
		t.Fatal("a reused pid must not count as a running postmaster")
	}
	if err := postgres.Stop(context.Background(), layout); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if !alive[4242] || len(procs.killed) != 0 {
		t.Fatalf("the foreign process was stopped (alive=%v killed=%v)", alive[4242], procs.killed)
	}
	if _, err := os.Stat(pidPath); !os.IsNotExist(err) {
		t.Fatalf("expected the stale postmaster.pid to be removed, got %v", err)
	}
}
