package localserver

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"odea/connector/internal/testhome"
)

func TestProcessIdentityMatchesOnlyItsOwnProgram(t *testing.T) {
	testhome.Set(t, "/home/alice")
	home := NewLayout("/home/alice/.odea-server", "linux")
	custom := NewLayout("/srv/odea", "linux")
	windows := Layout{GOOS: "windows", ServerBinary: `C:\Users\Alice\.odea-server\bin\odea-server.exe`, Root: `C:\Users\Alice\.odea-server`, PGDataDir: `C:\Users\Alice\.odea-server\pgdata`}
	cases := []struct {
		name     string
		identity processIdentity
		argv     []string
		want     bool
	}{
		{"server on Unix", serverIdentity(home), []string{"/home/alice/.odea-server/bin/odea-server"}, true},
		{"server on Windows", serverIdentity(windows), []string{`c:\users\Alice\.odea-server\bin\odea-server.EXE`}, true},
		{"another odea-server", serverIdentity(home), []string{"/srv/odea/bin/odea-server"}, false},
		{"another odea-server on Windows", serverIdentity(windows), []string{`D:\odea\bin\odea-server.exe`}, false},
		{"odea-server found through PATH", serverIdentity(home), []string{"odea-server"}, false},
		{"postmaster", postgresIdentity(home), []string{"/home/alice/.odea-server/pg/bin/postgres", "-D", "/home/alice/.odea-server/pgdata"}, true},
		{"postmaster with a trailing slash", postgresIdentity(home), []string{"postgres", "-D/home/alice/.odea-server/pgdata/"}, true},
		{"postmaster on Windows", postgresIdentity(windows), []string{"postgres.exe", "-D", "c:/users/alice/.odea-server/pgdata"}, true},
		{"another cluster", postgresIdentity(home), []string{"/opt/homebrew/bin/postgres", "-D", "/opt/homebrew/var/postgresql@17"}, false},
		{"another cluster on Windows", postgresIdentity(windows), []string{"postgres.exe", "-D", "C:/Program Files/PostgreSQL/17/data"}, false},
		{"folder differing by case on Linux", postgresIdentity(home), []string{"postgres", "-D", "/home/Alice/.odea-server/pgdata"}, false},
		{"postgres without a data folder", postgresIdentity(home), []string{"postgres"}, false},
		{"supervisor under any binary name", supervisorIdentity(custom), []string{"/tmp/odea-signed", "server", "run", "--root", "/srv/odea"}, true},
		{"supervisor with an attached root", supervisorIdentity(custom), []string{"odea", "server", "run", "--root=/srv/odea"}, true},
		{"supervisor of the default folder", supervisorIdentity(home), []string{"odea", "server", "run"}, true},
		{"default supervisor seen from another folder", supervisorIdentity(custom), []string{"odea", "server", "run"}, false},
		{"supervisor of another folder", supervisorIdentity(home), []string{"odea", "server", "run", "--root", "/srv/odea"}, false},
		{"connector service reusing the supervisor pid", supervisorIdentity(home), []string{"/home/alice/.local/bin/odea", "connector"}, false},
		{"bare command reusing the supervisor pid", supervisorIdentity(home), []string{"bash"}, false},
		{"editor reusing the postmaster pid", postgresIdentity(home), []string{"/usr/bin/vim", "postgres"}, false},
		{"empty command line", postgresIdentity(home), nil, false},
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
	if procs.State(os.Getpid(), postgresIdentity(Layout{PGDataDir: t.TempDir()})) != processGone {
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
	procs := &fakeProcessController{alive: alive, argv: map[int][]string{4242: {"/opt/homebrew/bin/postgres", "-D", "/other/folder"}}}
	runner := &fakeCommandRunner{pgDir: layout.PGDataDir, alive: alive}
	postgres := PostgresController{Runner: runner, Processes: procs}

	if running, _ := postgres.IsRunning(layout); running {
		t.Fatal("a reused pid must not count as a running postmaster")
	}
	if err := postgres.Stop(context.Background(), layout); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if !alive[4242] || len(procs.killed) != 0 || len(runner.calls) != 0 {
		t.Fatalf("the other PostgreSQL was stopped (alive=%v killed=%v calls=%v)", alive[4242], procs.killed, runner.calls)
	}
	if _, err := os.Stat(pidPath); !os.IsNotExist(err) {
		t.Fatalf("expected the stale postmaster.pid to be removed, got %v", err)
	}
}
