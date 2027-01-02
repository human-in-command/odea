package localserver

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"odea/connector/internal/machine"
)

const odeaConfIncludeLine = "include_if_exists = 'odea.conf'"

type PostgresController struct {
	Runner    CommandRunner
	Processes ProcessController
	WaitStep  func(ctx context.Context, delay time.Duration) error
}

func (p PostgresController) runner() CommandRunner {
	if p.Runner != nil {
		return p.Runner
	}
	return NewCommandRunner()
}

func (p PostgresController) processes() ProcessController {
	if p.Processes != nil {
		return p.Processes
	}
	return NewProcessController()
}

func (p PostgresController) sleep(ctx context.Context, delay time.Duration) error {
	if p.WaitStep != nil {
		return p.WaitStep(ctx, delay)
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

func (p PostgresController) Bootstrap(ctx context.Context, layout Layout, cfg ServerConfig, sec ServerSecrets) error {
	if err := ValidateUnixSocketPath(layout.PGSocketDir, layout.GOOS); err != nil {
		return err
	}
	if err := p.ensureClusterInitialized(ctx, layout, cfg, sec); err != nil {
		return err
	}
	if err := p.writeHardenedConfig(layout, cfg); err != nil {
		return err
	}
	if err := p.Start(ctx, layout, cfg); err != nil {
		return err
	}
	defer func() {
		stopCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		_ = p.Stop(stopCtx, layout)
	}()

	if err := p.WaitReady(ctx, layout, cfg, cfg.PGAdminRole, "postgres", 30*time.Second); err != nil {
		return err
	}
	roleSQL, err := RenderBootstrapRoleSQL(cfg.PGAppRole, sec.PGAppPassword, cfg.PGDatabase)
	if err != nil {
		return err
	}
	if err := p.runAdminSQL(ctx, layout, cfg, sec.PGAdminPassword, "postgres", roleSQL); err != nil {
		return fmt.Errorf("bootstrap PostgreSQL role and database: %w", err)
	}
	extSQL, err := RenderBootstrapExtensionSQL(cfg.PGAppRole)
	if err != nil {
		return err
	}
	if err := p.runAdminSQL(ctx, layout, cfg, sec.PGAdminPassword, cfg.PGDatabase, extSQL); err != nil {
		return fmt.Errorf("bootstrap PostgreSQL extensions: %w", err)
	}
	return nil
}

func (p PostgresController) ensureClusterInitialized(ctx context.Context, layout Layout, cfg ServerConfig, sec ServerSecrets) error {
	if machine.IsRegularFile(filepath.Join(layout.PGDataDir, "PG_VERSION")) {
		return nil
	}
	if err := os.MkdirAll(layout.TmpDir, 0o700); err != nil {
		return err
	}
	pwFile, err := os.CreateTemp(layout.TmpDir, ".pgpw-*.tmp")
	if err != nil {
		return fmt.Errorf("create initdb password file: %w", err)
	}
	pwPath := pwFile.Name()
	defer func() { _ = os.Remove(pwPath) }()
	if _, err := pwFile.WriteString(sec.PGAdminPassword + "\n"); err != nil {
		_ = pwFile.Close()
		return err
	}
	if err := pwFile.Close(); err != nil {
		return err
	}
	if layout.GOOS != "windows" {
		if err := os.Chmod(pwPath, 0o600); err != nil {
			return err
		}
	}
	initdbBin := layout.PostgresBinary("initdb")
	args := []string{
		"-D", layout.PGDataDir,
		"-U", cfg.PGAdminRole,
		"--pwfile=" + pwPath,
		"--auth-local=scram-sha-256",
		"--auth-host=scram-sha-256",
		"--encoding=UTF8",
		"--locale-provider=builtin",
		"--builtin-locale=C.UTF-8",
	}
	out, err := p.runner().Run(ctx, initdbBin, args, machine.StripServerSecrets(os.Environ()), "")
	if err != nil {
		return fmt.Errorf("initdb failed: %w (%s)", err, out)
	}
	if layout.GOOS != "windows" {
		_ = os.Chmod(layout.PGDataDir, 0o700)
	}
	return machine.ProtectDir(layout.PGDataDir)
}

func (p PostgresController) writeHardenedConfig(layout Layout, cfg ServerConfig) error {
	hbaPath := filepath.Join(layout.PGDataDir, "pg_hba.conf")
	if err := machine.WriteAtomic(hbaPath, []byte(RenderPGHBA(layout.GOOS)), 0o600); err != nil {
		return fmt.Errorf("write pg_hba.conf: %w", err)
	}
	odeaConfPath := filepath.Join(layout.PGDataDir, "odea.conf")
	if err := machine.WriteAtomic(odeaConfPath, []byte(RenderPostgresqlConf(layout.GOOS, layout.PGSocketDir, cfg.PGPort)), 0o600); err != nil {
		return fmt.Errorf("write odea.conf: %w", err)
	}
	pgConfPath := filepath.Join(layout.PGDataDir, "postgresql.conf")
	existing, err := os.ReadFile(pgConfPath)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("read postgresql.conf: %w", err)
	}
	if !strings.Contains(string(existing), odeaConfIncludeLine) {
		updated := strings.TrimRight(string(existing), "\r\n") + "\n" + odeaConfIncludeLine + "\n"
		if err := machine.WriteAtomic(pgConfPath, []byte(updated), 0o600); err != nil {
			return fmt.Errorf("update postgresql.conf: %w", err)
		}
	}
	return machine.ProtectDir(layout.PGDataDir)
}

func (p PostgresController) runAdminSQL(ctx context.Context, layout Layout, cfg ServerConfig, adminPassword, dbName, sqlText string) error {
	psqlBin := layout.PostgresBinary("psql")
	args := []string{"--no-psqlrc", "-v", "ON_ERROR_STOP=1", "-U", cfg.PGAdminRole, "-d", dbName}
	if layout.GOOS == "windows" {
		args = append(args, "-h", "127.0.0.1", "-p", strconv.Itoa(cfg.PGPort))
	} else {
		args = append(args, "-h", layout.PGSocketDir)
	}
	env := append(machine.StripServerSecrets(os.Environ()), "PGPASSWORD="+adminPassword)
	out, err := p.runner().Run(ctx, psqlBin, args, env, sqlText)
	if err != nil {
		return fmt.Errorf("psql %s: %w (%s)", dbName, err, out)
	}
	return nil
}

func (p PostgresController) Start(ctx context.Context, layout Layout, cfg ServerConfig) error {
	if err := ValidateUnixSocketPath(layout.PGSocketDir, layout.GOOS); err != nil {
		return err
	}
	if err := os.MkdirAll(layout.PGSocketDir, 0o700); err != nil {
		return err
	}
	if layout.GOOS != "windows" {
		if err := os.Chmod(layout.PGSocketDir, 0o700); err != nil {
			return err
		}
	}
	if err := p.cleanStaleOrOrphan(ctx, layout); err != nil {
		return err
	}
	if err := p.writeHardenedConfig(layout, cfg); err != nil {
		return err
	}
	pgCtlBin := layout.PostgresBinary("pg_ctl")
	args := []string{"-w", "-t", "30", "-D", layout.PGDataDir, "-l", layout.PGLogPath, "start"}
	out, err := p.runner().Run(ctx, pgCtlBin, args, machine.StripServerSecrets(os.Environ()), "")
	if err != nil {
		return fmt.Errorf("pg_ctl start failed: %w (%s)", err, out)
	}
	return nil
}

func (p PostgresController) cleanStaleOrOrphan(ctx context.Context, layout Layout) error {
	pidPath := filepath.Join(layout.PGDataDir, "postmaster.pid")
	pid := readPIDFile(pidPath)
	if pid <= 0 {
		return nil
	}
	if p.processes().Alive(pid, postgresIdentity) {
		return p.Stop(ctx, layout)
	}
	_ = os.Remove(pidPath)
	return nil
}

func (p PostgresController) Stop(ctx context.Context, layout Layout) error {
	pidPath := filepath.Join(layout.PGDataDir, "postmaster.pid")
	pid := readPIDFile(pidPath)
	if pid <= 0 {
		return nil
	}
	if !p.processes().Alive(pid, postgresIdentity) {
		_ = os.Remove(pidPath)
		return nil
	}
	pgCtlBin := layout.PostgresBinary("pg_ctl")
	env := machine.StripServerSecrets(os.Environ())
	_, err := p.runner().Run(ctx, pgCtlBin, []string{"-w", "-t", "20", "-D", layout.PGDataDir, "-m", "fast", "stop"}, env, "")
	if err == nil && !p.processes().Alive(pid, postgresIdentity) {
		return nil
	}
	_, _ = p.runner().Run(ctx, pgCtlBin, []string{"-w", "-t", "10", "-D", layout.PGDataDir, "-m", "immediate", "stop"}, env, "")
	if p.processes().Alive(pid, postgresIdentity) {
		_ = p.processes().ForceKill(pid)
		deadline := time.Now().Add(5 * time.Second)
		for p.processes().Alive(pid, postgresIdentity) && time.Now().Before(deadline) {
			if err := p.sleep(ctx, 100*time.Millisecond); err != nil {
				break
			}
		}
	}
	if !p.processes().Alive(pid, postgresIdentity) {
		_ = os.Remove(pidPath)
	}
	return nil
}

func (p PostgresController) IsRunning(layout Layout) (bool, int) {
	pid := readPIDFile(filepath.Join(layout.PGDataDir, "postmaster.pid"))
	if pid <= 0 {
		return false, 0
	}
	if !p.processes().Alive(pid, postgresIdentity) {
		return false, 0
	}
	return true, pid
}

func (p PostgresController) WaitReady(ctx context.Context, layout Layout, cfg ServerConfig, role, dbName string, timeout time.Duration) error {
	pgIsReady := layout.PostgresBinary("pg_isready")
	args := []string{"-q", "-U", role, "-d", dbName}
	if layout.GOOS == "windows" {
		args = append(args, "-h", "127.0.0.1", "-p", strconv.Itoa(cfg.PGPort))
	} else {
		args = append(args, "-h", layout.PGSocketDir)
	}
	env := machine.StripServerSecrets(os.Environ())
	deadline := time.Now().Add(timeout)
	for {
		if _, err := p.runner().Run(ctx, pgIsReady, args, env, ""); err == nil {
			return nil
		}
		if !time.Now().Before(deadline) {
			return fmt.Errorf("PostgreSQL did not become ready within %s", timeout)
		}
		if err := p.sleep(ctx, 250*time.Millisecond); err != nil {
			return err
		}
	}
}
