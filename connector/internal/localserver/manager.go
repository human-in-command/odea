package localserver

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"odea/connector/internal/machine"
)

const (
	readyWaitTimeout  = 60 * time.Second
	stopWaitTimeout   = 60 * time.Second
	readyPollInterval = 250 * time.Millisecond
)

type Manager struct {
	Layout Layout
	Deps   Dependencies
}

func NewManager(deps Dependencies) Manager {
	rootDir := strings.TrimSpace(deps.RootDir)
	if rootDir == "" {
		rootDir = DefaultRootDir(machine.PersonalFolder())
	}
	return Manager{
		Layout: NewLayout(rootDir, deps.resolvedGOOS()),
		Deps:   deps,
	}
}

func (m Manager) Install(ctx context.Context, opts InstallOptions) error {
	out := writerOrDiscard(opts.Output)

	floor := CheckFloor(m.probeHost())
	if !floor.Supported {
		return errors.New(floor.Error())
	}

	port := opts.Port
	if port == 0 {
		port = DefaultPort
	}
	listenAddr, err := LoopbackListenAddr(port)
	if err != nil {
		return err
	}
	baseURL, err := ValidateReleaseURL(opts.ReleaseURL)
	if err != nil {
		return err
	}
	trustedKeys, err := resolveTrustedKeys(opts.TrustedKeys)
	if err != nil {
		return err
	}
	if err := ValidateUnixSocketPath(m.Layout.PGSocketDir, m.Layout.GOOS); err != nil {
		return err
	}
	if m.isAnyProcessRunning() {
		return errors.New("local Odea server is already running; stop it first with 'odea server stop'")
	}
	if err := m.portChecker().CheckAvailable(listenAddr); err != nil {
		return err
	}

	target := m.Deps.resolvedTarget()
	versionTag := NormalizeVersionTag(opts.Version)
	fetcher := ReleaseFetcher{Client: m.httpClient()}

	relManifest, bundleEntry, pgManifest, pgEntry, err := m.fetchVerifiedManifests(ctx, fetcher, baseURL, versionTag, target, trustedKeys)
	if err != nil {
		return err
	}

	if err := m.Layout.EnsureDirectories(); err != nil {
		return err
	}
	if err := m.downloadAndExtractAll(ctx, fetcher, baseURL, relManifest, bundleEntry, pgManifest, pgEntry, out); err != nil {
		return err
	}

	cfg, sec, err := m.prepareConfigAndSecrets(listenAddr, relManifest, pgManifest, target, opts.NoService)
	if err != nil {
		return err
	}

	_, _ = fmt.Fprintln(out, "Initializing PostgreSQL 17 with scram-sha-256 and non-superuser role...")
	if err := m.postgresController().Bootstrap(ctx, m.Layout, cfg, sec); err != nil {
		return err
	}

	serviceNote := m.installAndStart(ctx, cfg, opts.NoService)
	if serviceNote.err != nil {
		return serviceNote.err
	}

	if err := m.waitForReady(ctx, cfg.ListenAddr, readyWaitTimeout); err != nil {
		return fmt.Errorf("local server installed but did not become ready at http://%s: %w", cfg.ListenAddr, err)
	}

	_, _ = fmt.Fprintf(out, "Odea local server %s installed in %s\n", cfg.OdeaVersion, m.Layout.Root)
	_, _ = fmt.Fprintf(out, "Web interface: http://%s\n", cfg.ListenAddr)
	_, _ = fmt.Fprintf(out, "Service: %s\n", serviceNote.detail)
	_, _ = fmt.Fprintln(out, "Security note: local non-Docker mode runs under your OS user account; untrusted agents running as the same user can access local files.")
	return nil
}

func (m Manager) Start(ctx context.Context, output io.Writer) error {
	out := writerOrDiscard(output)
	if !m.Layout.IsInstalled() {
		return fmt.Errorf("local Odea server is not installed in %s; run 'odea server install'", m.Layout.Root)
	}
	cfg, err := LoadServerConfig(m.Layout.ConfigPath)
	if err != nil {
		return err
	}
	if _, err := LoadServerSecrets(m.Layout.SecretsPath); err != nil {
		return err
	}
	if healthy, ready := m.probeHealth(ctx, cfg.ListenAddr); healthy && ready && m.isSupervisorRunning() {
		_, _ = fmt.Fprintf(out, "Odea local server is already running at http://%s\n", cfg.ListenAddr)
		return nil
	}

	if !m.isSupervisorRunning() {
		if err := m.stopProcesses(ctx, m.hasRecordedPID()); err != nil {
			return err
		}
		if err := m.portChecker().CheckAvailable(cfg.ListenAddr); err != nil {
			return err
		}
	}

	svc := m.serviceController()
	if cfg.ServiceEnabled && svc.Available() {
		if err := svc.Start(); err != nil {
			return err
		}
	} else {
		if err := m.launchDetachedSupervisor(); err != nil {
			return err
		}
	}

	if err := m.waitForReady(ctx, cfg.ListenAddr, readyWaitTimeout); err != nil {
		return fmt.Errorf("local server did not become ready at http://%s: %w", cfg.ListenAddr, err)
	}
	_, _ = fmt.Fprintf(out, "Odea local server started at http://%s\n", cfg.ListenAddr)
	return nil
}

func (m Manager) Stop(ctx context.Context, output io.Writer) error {
	out := writerOrDiscard(output)
	recorded := m.hasRecordedPID()
	svc := m.serviceController()
	if svc.Available() {
		if status, _, _ := svc.Status(m.Layout); status == ServiceInstalledRunning || status == ServiceInstalledStopped {
			_ = svc.Stop()
		}
	}

	if err := m.stopProcesses(ctx, recorded); err != nil {
		return err
	}
	_, _ = fmt.Fprintln(out, "Odea local server stopped.")
	return nil
}

func (m Manager) Status(ctx context.Context) StatusReport {
	svcStatus, svcDetail, linger := m.serviceController().Status(m.Layout)
	report := StatusReport{
		State:         StateNotInstalled,
		RootDir:       m.Layout.Root,
		ServiceStatus: svcStatus,
		ServiceDetail: svcDetail,
		LingerState:   linger,
		DataPresent:   m.Layout.HasData(),
	}
	if !m.Layout.IsInstalled() {
		return report
	}
	cfg, err := LoadServerConfig(m.Layout.ConfigPath)
	if err != nil {
		report.State = StateDegraded
		report.Detail = err.Error()
		return report
	}
	report.ListenAddr = cfg.ListenAddr
	report.OdeaVersion = cfg.OdeaVersion
	report.PGVersion = cfg.PGVersion

	procs := m.processes()
	if supPID := readPIDFile(m.Layout.SupervisorPIDPath); procs.State(supPID, supervisorIdentity(m.Layout)) != processGone {
		report.SupervisorPID = supPID
	}
	if srvPID := readPIDFile(m.Layout.ServerPIDPath); procs.State(srvPID, serverIdentity(m.Layout)) != processGone {
		report.ServerPID = srvPID
	}
	if pgRunning, pgPID := m.postgresController().IsRunning(m.Layout); pgRunning {
		report.PostgresPID = pgPID
	}

	healthy, ready := m.probeHealth(ctx, cfg.ListenAddr)
	report.Healthy = healthy && ready

	switch {
	case report.Healthy && report.PostgresPID > 0:
		report.State = StateRunning
	case report.SupervisorPID == 0 && report.ServerPID == 0 && report.PostgresPID == 0 && !healthy:
		report.State = StateStopped
	case healthy && !ready:
		report.State = StateStarting
	default:
		report.State = StateDegraded
	}
	return report
}

func (m Manager) Uninstall(ctx context.Context, opts UninstallOptions) error {
	out := writerOrDiscard(opts.Output)
	if err := m.Stop(ctx, io.Discard); err != nil {
		return fmt.Errorf("nothing removed, the server could not be stopped: %w", err)
	}

	svcMsg, err := m.serviceController().Remove(m.Layout)
	if err != nil {
		return fmt.Errorf("remove user service: %w", err)
	}
	if opts.Purge {
		if err := os.RemoveAll(m.Layout.Root); err != nil {
			return fmt.Errorf("purge %s: %w", m.Layout.Root, err)
		}
		_, _ = fmt.Fprintf(out, "Service: %s\n", svcMsg)
		_, _ = fmt.Fprintf(out, "Purged %s completely (PostgreSQL data, attachments, and secrets removed).\n", m.Layout.Root)
		return nil
	}

	runtimeDirs := []string{
		m.Layout.BinDir,
		m.Layout.WebDir,
		m.Layout.PGDir,
		m.Layout.RunDir,
		m.Layout.LogsDir,
		m.Layout.TmpDir,
		m.Layout.ThumbnailsDir,
		m.Layout.BinariesDir,
		m.Layout.ServiceDir,
	}
	for _, dirPath := range runtimeDirs {
		if err := os.RemoveAll(dirPath); err != nil {
			return fmt.Errorf("remove %s: %w", dirPath, err)
		}
	}
	_, _ = fmt.Fprintf(out, "Service: %s\n", svcMsg)
	_, _ = fmt.Fprintf(out, "Uninstalled server binaries from %s. Data preserved in pgdata/, attachments/, config.json, and secrets.json (pass --purge to delete).\n", m.Layout.Root)
	return nil
}

func (m Manager) Run(ctx context.Context) error {
	return Supervisor(m).Run(ctx)
}

type serviceInstallOutcome struct {
	detail string
	err    error
}

func (m Manager) installAndStart(ctx context.Context, cfg ServerConfig, noService bool) serviceInstallOutcome {
	svc := m.serviceController()
	serviceBin := m.serviceBinaryPath()
	if noService {
		if err := m.launchDetachedSupervisor(); err != nil {
			return serviceInstallOutcome{err: err}
		}
		return serviceInstallOutcome{detail: "disabled (--no-service); started directly in background"}
	}
	detail, err := svc.Install(serviceBin, m.Layout)
	if err != nil {
		return serviceInstallOutcome{err: fmt.Errorf("install user service: %w", err)}
	}
	if svc.Available() {
		if err := svc.Start(); err != nil {
			return serviceInstallOutcome{err: fmt.Errorf("start user service: %w", err)}
		}
		return serviceInstallOutcome{detail: detail}
	}
	if err := m.launchDetachedSupervisor(); err != nil {
		return serviceInstallOutcome{err: err}
	}
	return serviceInstallOutcome{detail: detail + "; started directly in background"}
}

func (m Manager) hasRecordedPID() bool {
	for _, pidPath := range []string{m.Layout.SupervisorPIDPath, m.Layout.ServerPIDPath, postmasterPIDPath(m.Layout)} {
		if readPIDFile(pidPath) > 0 {
			return true
		}
	}
	return false
}

func (m Manager) stopProcesses(ctx context.Context, recorded bool) error {
	procs := m.processes()
	stopper := m.stopper()
	err := errors.Join(
		stopper.stopKeepingRecord(ctx, m.Layout.SupervisorPIDPath, supervisorIdentity(m.Layout), procs.SignalSupervisorStop, stopWaitTimeout),
		stopper.stopKeepingRecord(ctx, m.Layout.ServerPIDPath, serverIdentity(m.Layout), procs.SignalServerStop, serverStopGracePeriod),
	)
	if err != nil {
		return err
	}
	if recorded {
		if err := m.refuseWhileAnswering(ctx); err != nil {
			return err
		}
	}
	_ = os.Remove(m.Layout.SupervisorPIDPath)
	_ = os.Remove(m.Layout.ServerPIDPath)
	return m.postgresController().Stop(ctx, m.Layout)
}

func (m Manager) stopper() processStopper {
	return processStopper{processes: m.processes(), sleep: m.sleep, now: m.Deps.resolvedNow}
}

func (m Manager) launchDetachedSupervisor() error {
	binaryPath := m.serviceBinaryPath()
	_, err := m.processes().StartDetachedSupervisor(binaryPath, m.Layout.Root, m.Layout.SupervisorLogPath)
	return err
}

func (m Manager) serviceBinaryPath() string {
	if machine.IsRegularFile(m.Layout.ConnectorBinary) {
		return m.Layout.ConnectorBinary
	}
	if m.Deps.ResolveSelf != nil {
		if resolved, err := m.Deps.ResolveSelf(); err == nil && resolved != "" {
			return resolved
		}
	}
	if exe, err := os.Executable(); err == nil && exe != "" {
		return exe
	}
	return m.Layout.ConnectorBinary
}

func (m Manager) waitForReady(ctx context.Context, listenAddr string, timeout time.Duration) error {
	deadline := m.Deps.resolvedNow().Add(timeout)
	for {
		if healthy, ready := m.probeHealth(ctx, listenAddr); healthy && ready {
			return nil
		}
		if !m.Deps.resolvedNow().Before(deadline) {
			return fmt.Errorf("timed out after %s waiting for /readyz", timeout)
		}
		if err := m.sleep(ctx, readyPollInterval); err != nil {
			return err
		}
	}
}

func (m Manager) isSupervisorRunning() bool {
	pid := readPIDFile(m.Layout.SupervisorPIDPath)
	return m.processes().State(pid, supervisorIdentity(m.Layout)) != processGone
}

func (m Manager) isAnyProcessRunning() bool {
	if m.isSupervisorRunning() {
		return true
	}
	if srvPID := readPIDFile(m.Layout.ServerPIDPath); m.processes().State(srvPID, serverIdentity(m.Layout)) != processGone {
		return true
	}
	pgRunning, _ := m.postgresController().IsRunning(m.Layout)
	return pgRunning
}

func (m Manager) refuseWhileAnswering(ctx context.Context) error {
	cfg, err := LoadServerConfig(m.Layout.ConfigPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("cannot check that the server is stopped, unreadable %s: %w", m.Layout.ConfigPath, err)
	}
	if healthy, _ := m.probeHealth(ctx, cfg.ListenAddr); healthy {
		return fmt.Errorf("a server still answers at http://%s but none of its processes can be stopped from here; if it was started from an administrator terminal, run 'odea server stop' there, and if it is another Odea instance, stop that one first", cfg.ListenAddr)
	}
	return nil
}

func (m Manager) probeHost() HostFacts {
	if m.Deps.ProbeHost != nil {
		return m.Deps.ProbeHost()
	}
	return ProbeHostFacts()
}

func (m Manager) httpClient() *http.Client {
	if m.Deps.HTTPClient != nil {
		return m.Deps.HTTPClient
	}
	return NewReleaseHTTPClient(nil, 10*time.Minute)
}

func (m Manager) portChecker() PortChecker {
	if m.Deps.Ports != nil {
		return m.Deps.Ports
	}
	return NewPortChecker()
}

func (m Manager) serviceController() ServiceController {
	if m.Deps.Service != nil {
		return m.Deps.Service
	}
	return NewServiceController()
}

func (m Manager) processes() ProcessController {
	if m.Deps.Processes != nil {
		return m.Deps.Processes
	}
	return NewProcessController()
}

func (m Manager) postgresController() PostgresController {
	return PostgresController{
		Runner:    m.Deps.Runner,
		Processes: m.processes(),
		WaitStep:  m.Deps.WaitStep,
	}
}

func (m Manager) probeHealth(ctx context.Context, listenAddr string) (bool, bool) {
	if m.Deps.ProbeHealth != nil {
		return m.Deps.ProbeHealth(ctx, listenAddr)
	}
	return probeHTTPHealth(ctx, m.Deps.HTTPClient, listenAddr)
}

func (m Manager) sleep(ctx context.Context, delay time.Duration) error {
	if m.Deps.WaitStep != nil {
		return m.Deps.WaitStep(ctx, delay)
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

func writerOrDiscard(out io.Writer) io.Writer {
	if out == nil {
		return io.Discard
	}
	return out
}
