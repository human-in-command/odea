package localserver

import (
	"context"
	"io"
	"os"
	"slices"
	"testing"
	"time"
)

func answeringManager(t *testing.T, pids []int) (Manager, *fakeCommandRunner, *fakeProcessController) {
	t.Helper()
	layout := NewLayout(DefaultRootDir(shortHome(t)), "linux")
	for _, dir := range []string{layout.RunDir, layout.PGDataDir, layout.BinDir, layout.PGBinDir} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
	}
	for _, path := range []string{layout.ServerBinary, layout.PostgresBinary("postgres")} {
		if err := os.WriteFile(path, nil, 0o700); err != nil {
			t.Fatalf("write %s: %v", path, err)
		}
	}
	if err := SaveServerConfig(layout.ConfigPath, ServerConfig{Format: ConfigFormat, ListenAddr: "127.0.0.1:7820"}); err != nil {
		t.Fatalf("SaveServerConfig: %v", err)
	}
	sec, err := GenerateServerSecrets(nil)
	if err != nil {
		t.Fatalf("GenerateServerSecrets: %v", err)
	}
	if err := SaveServerSecrets(layout.SecretsPath, sec); err != nil {
		t.Fatalf("SaveServerSecrets: %v", err)
	}
	for idx, pid := range pids {
		if err := writePIDFile(recordPaths(layout)[idx], pid); err != nil {
			t.Fatalf("write pid: %v", err)
		}
	}
	runner := &fakeCommandRunner{pgDir: layout.PGDataDir}
	procs := &fakeProcessController{alive: map[int]bool{}}
	return NewManager(Dependencies{
		GOOS: "linux", GOARCH: "amd64", RootDir: layout.Root, Runner: runner, Ports: fakePortChecker{busyAddr: "127.0.0.1:7820"},
		Service: &fakeServiceController{}, Processes: procs,
		WaitStep:    func(context.Context, time.Duration) error { return nil },
		ProbeHealth: func(context.Context, string) (bool, bool) { return true, true },
	}), runner, procs
}

func recordPaths(layout Layout) []string {
	return []string{layout.SupervisorPIDPath, layout.ServerPIDPath, postmasterPIDPath(layout)}
}

func TestAnsweringServerIsNeverDeclaredStopped(t *testing.T) {
	pids := []int{9001, 9002, 4242}
	actions := map[string]func(Manager) error{
		"stop":  func(mgr Manager) error { return mgr.Stop(context.Background(), io.Discard) },
		"start": func(mgr Manager) error { return mgr.Start(context.Background(), io.Discard) },
		"uninstall --purge": func(mgr Manager) error {
			return mgr.Uninstall(context.Background(), UninstallOptions{Purge: true, Output: io.Discard})
		},
	}
	for name, action := range actions {
		t.Run(name, func(t *testing.T) {
			mgr, runner, procs := answeringManager(t, pids)
			if err := action(mgr); err == nil {
				t.Fatal("expected an error while the address still answers")
			}
			var kept []int
			for _, path := range recordPaths(mgr.Layout) {
				kept = append(kept, readPIDFile(path))
			}
			if !slices.Equal(kept, pids) {
				t.Fatalf("recorded pids = %v, want %v kept", kept, pids)
			}
			if len(runner.calls) != 0 || len(procs.killed) != 0 {
				t.Fatalf("PostgreSQL was touched: calls=%v killed=%v", runner.calls, procs.killed)
			}
		})
	}
}

func TestStopIgnoresAnotherServerWhenNothingIsRecorded(t *testing.T) {
	mgr, _, _ := answeringManager(t, nil)
	if err := mgr.Stop(context.Background(), io.Discard); err != nil {
		t.Fatalf("Stop blocked by another installation: %v", err)
	}
	if err := mgr.Uninstall(context.Background(), UninstallOptions{Purge: true, Output: io.Discard}); err != nil {
		t.Fatalf("Uninstall blocked by another installation: %v", err)
	}
}
