package localserver

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSupervisorRecoversCrashAndStopsCleanly(t *testing.T) {
	home := t.TempDir()
	root := DefaultRootDir(home)
	layout := NewLayout(root, "linux")
	if err := layout.EnsureDirectories(); err != nil {
		t.Fatalf("EnsureDirectories: %v", err)
	}
	cfg := ServerConfig{
		Format:      ConfigFormat,
		ListenAddr:  "127.0.0.1:7820",
		PGDatabase:  DefaultDatabase,
		PGAdminRole: DefaultAdminRole,
		PGAppRole:   DefaultAppRole,
	}
	if err := SaveServerConfig(layout.ConfigPath, cfg); err != nil {
		t.Fatalf("SaveServerConfig: %v", err)
	}
	sec, err := GenerateServerSecrets(nil)
	if err != nil {
		t.Fatalf("GenerateServerSecrets: %v", err)
	}
	if err := SaveServerSecrets(layout.SecretsPath, sec); err != nil {
		t.Fatalf("SaveServerSecrets: %v", err)
	}
	if err := os.MkdirAll(layout.PGDataDir, 0o700); err != nil {
		t.Fatalf("mkdir pgdata: %v", err)
	}
	if err := os.WriteFile(filepath.Join(layout.PGDataDir, "postgresql.conf"), []byte("# base\n"), 0o600); err != nil {
		t.Fatalf("write postgresql.conf: %v", err)
	}

	alive := map[int]bool{}
	runner := &fakeCommandRunner{pgDir: layout.PGDataDir, alive: alive}
	procs := &fakeProcessController{alive: alive}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	starts := 0
	notified := ""
	secondExit := make(chan error, 1)
	procs.onServerStop = func() { secondExit <- nil }

	sup := Supervisor{
		Layout: layout,
		Deps: Dependencies{
			GOOS:      "linux",
			GOARCH:    "amd64",
			RootDir:   root,
			Runner:    runner,
			Ports:     fakePortChecker{},
			Processes: procs,
			WaitStep:  func(stepCtx context.Context, _ time.Duration) error { return stepCtx.Err() },
			NotifyReady: func(state string) error {
				notified = state
				return nil
			},
			ProbeHealth: func(_ context.Context, _ string) (bool, bool) {
				if starts >= 2 {
					cancel()
					return true, true
				}
				return true, true
			},
			StartServer: func(_ context.Context, _ Layout, _ []string) (int, <-chan error, error) {
				starts++
				if starts == 1 {
					exitCh := make(chan error, 1)
					exitCh <- os.ErrClosed
					delete(alive, 4242)
					return 7001, exitCh, nil
				}
				alive[7002] = true
				return 7002, secondExit, nil
			},
		},
	}

	if err := sup.Run(ctx); err != nil {
		t.Fatalf("Supervisor.Run: %v", err)
	}
	if starts < 2 {
		t.Fatalf("expected supervisor to restart crashed server, starts=%d", starts)
	}
	if notified != "READY=1" {
		t.Fatalf("expected READY=1 notification, got %q", notified)
	}
	if len(procs.serverStopSignals) == 0 || procs.serverStopSignals[len(procs.serverStopSignals)-1] != 7002 {
		t.Fatalf("expected graceful server stop signal for 7002, got %v", procs.serverStopSignals)
	}
	if alive[4242] {
		t.Fatal("expected PostgreSQL stopped on clean supervisor shutdown")
	}
}
