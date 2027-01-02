package localserver

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"odea/connector/internal/machine"
)

const (
	supervisorInitialBackoff = 1 * time.Second
	supervisorMaxBackoff     = 10 * time.Second
	supervisorHealthyReset   = 30 * time.Second
	supervisorPGPollInterval = 2 * time.Second
	serverStopGracePeriod    = 15 * time.Second
)

type Supervisor struct {
	Layout Layout
	Deps   Dependencies
}

func (s Supervisor) Run(parentCtx context.Context) error {
	if err := s.ensureRunDirs(); err != nil {
		return err
	}
	lock, err := machine.LocalePath().Lock(s.Layout.LockPath)
	if err != nil {
		return fmt.Errorf("acquire supervisor lock: %w", err)
	}
	if lock == nil {
		return errors.New("odea local server supervisor is already running")
	}
	defer func() { _ = lock.Release() }()

	if err := writePIDFile(s.Layout.SupervisorPIDPath, os.Getpid()); err != nil {
		return fmt.Errorf("write supervisor pid: %w", err)
	}
	defer func() { _ = os.Remove(s.Layout.SupervisorPIDPath) }()

	cfg, err := LoadServerConfig(s.Layout.ConfigPath)
	if err != nil {
		return fmt.Errorf("load server config: %w", err)
	}
	sec, err := LoadServerSecrets(s.Layout.SecretsPath)
	if err != nil {
		return fmt.Errorf("load server secrets: %w", err)
	}

	ctx, stopSignals := notifySupervisorStopContext(parentCtx)
	defer stopSignals()

	postgres := s.postgresController()
	s.cleanOrphans(ctx, postgres)

	if err := s.portChecker().CheckAvailable(cfg.ListenAddr); err != nil {
		return err
	}
	if err := postgres.Start(ctx, s.Layout, cfg); err != nil {
		return err
	}
	if err := postgres.WaitReady(ctx, s.Layout, cfg, cfg.PGAppRole, cfg.PGDatabase, 30*time.Second); err != nil {
		_ = postgres.Stop(context.Background(), s.Layout)
		return err
	}
	return s.superviseLoop(ctx, postgres, cfg, sec)
}

func (s Supervisor) ensureRunDirs() error {
	for _, dirPath := range []string{s.Layout.RunDir, s.Layout.PGSocketDir, s.Layout.LogsDir} {
		if err := os.MkdirAll(dirPath, 0o700); err != nil {
			return err
		}
		if s.Layout.GOOS != "windows" {
			_ = os.Chmod(dirPath, 0o700)
		}
	}
	return nil
}

func (s Supervisor) cleanOrphans(ctx context.Context, postgres PostgresController) {
	procs := s.processes()
	if oldPID := readPIDFile(s.Layout.ServerPIDPath); oldPID > 0 {
		if procs.Alive(oldPID, serverIdentity) {
			s.stopPIDWithFallback(ctx, oldPID, procs.SignalServerStop)
		}
		_ = os.Remove(s.Layout.ServerPIDPath)
	}
	if running, _ := postgres.IsRunning(s.Layout); running {
		_ = postgres.Stop(ctx, s.Layout)
	}
}

func (s Supervisor) superviseLoop(ctx context.Context, postgres PostgresController, cfg ServerConfig, sec ServerSecrets) error {
	backoff := supervisorInitialBackoff
	notifiedReady := false
	serverEnv := BuildServerEnv(os.Environ(), s.Layout, cfg, sec)

	for {
		if ctx.Err() != nil {
			s.shutdownPostgres(postgres)
			return nil
		}
		if running, _ := postgres.IsRunning(s.Layout); !running {
			if err := postgres.Start(ctx, s.Layout, cfg); err != nil {
				if waitErr := s.sleep(ctx, backoff); waitErr != nil {
					s.shutdownPostgres(postgres)
					return nil
				}
				backoff = nextBackoff(backoff)
				continue
			}
			_ = postgres.WaitReady(ctx, s.Layout, cfg, cfg.PGAppRole, cfg.PGDatabase, 30*time.Second)
		}

		startedAt := s.Deps.resolvedNow()
		serverPID, exitCh, err := s.startServerChild(ctx, serverEnv)
		if err != nil {
			if waitErr := s.sleep(ctx, backoff); waitErr != nil {
				s.shutdownPostgres(postgres)
				return nil
			}
			backoff = nextBackoff(backoff)
			continue
		}
		_ = writePIDFile(s.Layout.ServerPIDPath, serverPID)

		stoppedByCtx := s.watchChild(ctx, postgres, cfg, serverPID, exitCh, &notifiedReady)
		_ = os.Remove(s.Layout.ServerPIDPath)
		if stoppedByCtx {
			s.shutdownPostgres(postgres)
			return nil
		}
		if s.Deps.resolvedNow().Sub(startedAt) >= supervisorHealthyReset {
			backoff = supervisorInitialBackoff
		}
		if waitErr := s.sleep(ctx, backoff); waitErr != nil {
			s.shutdownPostgres(postgres)
			return nil
		}
		backoff = nextBackoff(backoff)
	}
}

func (s Supervisor) watchChild(ctx context.Context, postgres PostgresController, cfg ServerConfig, serverPID int, exitCh <-chan error, notifiedReady *bool) bool {
	pollDelay := supervisorPGPollInterval
	if s.Deps.WaitStep != nil {
		pollDelay = 10 * time.Millisecond
	}
	for {
		if !*notifiedReady {
			if _, ready := s.probeHealth(ctx, cfg.ListenAddr); ready {
				*notifiedReady = true
				s.notifyReady("READY=1")
			}
		}
		if s.Deps.WaitStep != nil {
			select {
			case <-ctx.Done():
				s.stopChildGracefully(serverPID, exitCh)
				return true
			case <-exitCh:
				return false
			default:
			}
			if err := s.sleep(ctx, pollDelay); err != nil {
				s.stopChildGracefully(serverPID, exitCh)
				return true
			}
		} else {
			timer := time.NewTimer(pollDelay)
			select {
			case <-ctx.Done():
				timer.Stop()
				s.stopChildGracefully(serverPID, exitCh)
				return true
			case <-exitCh:
				timer.Stop()
				return false
			case <-timer.C:
			}
		}
		if running, _ := postgres.IsRunning(s.Layout); !running {
			if err := postgres.Start(ctx, s.Layout, cfg); err == nil {
				_ = postgres.WaitReady(ctx, s.Layout, cfg, cfg.PGAppRole, cfg.PGDatabase, 30*time.Second)
			}
		}
	}
}

func (s Supervisor) stopChildGracefully(serverPID int, exitCh <-chan error) {
	procs := s.processes()
	_ = procs.SignalServerStop(serverPID)
	graceCtx, cancel := context.WithTimeout(context.Background(), serverStopGracePeriod)
	defer cancel()
	select {
	case <-exitCh:
		return
	case <-graceCtx.Done():
	}
	if procs.Alive(serverPID, serverIdentity) {
		_ = procs.ForceKill(serverPID)
	}
	killCtx, killCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer killCancel()
	select {
	case <-exitCh:
	case <-killCtx.Done():
	}
}

func (s Supervisor) stopPIDWithFallback(ctx context.Context, pid int, signalFn func(int) error) {
	procs := s.processes()
	_ = signalFn(pid)
	deadline := s.Deps.resolvedNow().Add(serverStopGracePeriod)
	for procs.Alive(pid, serverIdentity) && s.Deps.resolvedNow().Before(deadline) {
		if err := s.sleep(ctx, 100*time.Millisecond); err != nil {
			break
		}
	}
	if procs.Alive(pid, serverIdentity) {
		_ = procs.ForceKill(pid)
	}
}

func (s Supervisor) shutdownPostgres(postgres PostgresController) {
	stopCtx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	_ = postgres.Stop(stopCtx, s.Layout)
}

func (s Supervisor) startServerChild(ctx context.Context, env []string) (int, <-chan error, error) {
	if s.Deps.StartServer != nil {
		return s.Deps.StartServer(ctx, s.Layout, env)
	}
	if err := os.MkdirAll(filepath.Dir(s.Layout.ServerLogPath), 0o700); err != nil {
		return 0, nil, err
	}
	logFile, err := os.OpenFile(s.Layout.ServerLogPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return 0, nil, fmt.Errorf("open server log: %w", err)
	}
	cmd := exec.Command(s.Layout.ServerBinary)
	hideCommandWindow(cmd)
	cmd.Dir = s.Layout.Root
	cmd.Env = env
	cmd.Stdin = nil
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	if err := cmd.Start(); err != nil {
		_ = logFile.Close()
		return 0, nil, fmt.Errorf("start odea-server: %w", err)
	}
	exitCh := make(chan error, 1)
	go func() {
		waitErr := cmd.Wait()
		_ = logFile.Close()
		exitCh <- waitErr
	}()
	return cmd.Process.Pid, exitCh, nil
}

func (s Supervisor) postgresController() PostgresController {
	return PostgresController{
		Runner:    s.Deps.Runner,
		Processes: s.processes(),
		WaitStep:  s.Deps.WaitStep,
	}
}

func (s Supervisor) portChecker() PortChecker {
	if s.Deps.Ports != nil {
		return s.Deps.Ports
	}
	return NewPortChecker()
}

func (s Supervisor) processes() ProcessController {
	if s.Deps.Processes != nil {
		return s.Deps.Processes
	}
	return NewProcessController()
}

func (s Supervisor) notifyReady(state string) {
	if s.Deps.NotifyReady != nil {
		_ = s.Deps.NotifyReady(state)
		return
	}
	_ = machine.SystemdNotify(state)
}

func (s Supervisor) probeHealth(ctx context.Context, listenAddr string) (bool, bool) {
	if s.Deps.ProbeHealth != nil {
		return s.Deps.ProbeHealth(ctx, listenAddr)
	}
	return probeHTTPHealth(ctx, s.Deps.HTTPClient, listenAddr)
}

func (s Supervisor) sleep(ctx context.Context, delay time.Duration) error {
	if s.Deps.WaitStep != nil {
		return s.Deps.WaitStep(ctx, delay)
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func nextBackoff(current time.Duration) time.Duration {
	doubled := current * 2
	if doubled > supervisorMaxBackoff {
		return supervisorMaxBackoff
	}
	return doubled
}

func probeHTTPHealth(ctx context.Context, client *http.Client, listenAddr string) (bool, bool) {
	httpClient := client
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 2 * time.Second}
	}
	healthOK := probeEndpointOK(ctx, httpClient, "http://"+listenAddr+"/healthz")
	if !healthOK {
		return false, false
	}
	readyOK := probeEndpointOK(ctx, httpClient, "http://"+listenAddr+"/readyz")
	return true, readyOK
}

func probeEndpointOK(ctx context.Context, client *http.Client, endpoint string) bool {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return false
	}
	resp, err := client.Do(req)
	if err != nil {
		return false
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	_ = resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}
