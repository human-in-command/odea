package localserver

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func shortHome(t *testing.T) string {
	t.Helper()
	home, err := os.MkdirTemp("", "odea-")
	if err != nil {
		t.Fatalf("create home: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(home) })
	return home
}

type fakePortChecker struct {
	busyAddr string
	pgPort   int
}

func (f fakePortChecker) CheckAvailable(listenAddr string) error {
	if f.busyAddr != "" && listenAddr == f.busyAddr {
		return errors.New("address " + listenAddr + " is already in use")
	}
	return nil
}

func (f fakePortChecker) AllocateLoopbackPort(preferred int) (int, error) {
	if f.pgPort > 0 {
		return f.pgPort, nil
	}
	return preferred, nil
}

type recordedCmd struct {
	name  string
	args  []string
	env   []string
	stdin string
}

type fakeCommandRunner struct {
	calls []recordedCmd
	pgDir string
	alive map[int]bool
}

func (r *fakeCommandRunner) Run(_ context.Context, name string, args []string, env []string, stdin string) (string, error) {
	r.calls = append(r.calls, recordedCmd{name: name, args: append([]string(nil), args...), env: append([]string(nil), env...), stdin: stdin})
	base := filepath.Base(name)
	switch base {
	case "initdb", "initdb.exe":
		if r.pgDir != "" {
			_ = os.MkdirAll(r.pgDir, 0o700)
			_ = os.WriteFile(filepath.Join(r.pgDir, "PG_VERSION"), []byte("17\n"), 0o600)
			_ = os.WriteFile(filepath.Join(r.pgDir, "postgresql.conf"), []byte("# default\n"), 0o600)
		}
	case "pg_ctl", "pg_ctl.exe":
		if len(args) > 0 && args[len(args)-1] == "start" && r.pgDir != "" {
			_ = os.WriteFile(filepath.Join(r.pgDir, "postmaster.pid"), []byte("4242\n"), 0o600)
			if r.alive != nil {
				r.alive[4242] = true
			}
		}
		if len(args) > 0 && args[len(args)-1] == "stop" && r.pgDir != "" {
			if r.alive != nil {
				delete(r.alive, 4242)
			}
			_ = os.Remove(filepath.Join(r.pgDir, "postmaster.pid"))
		}
	}
	return "ok", nil
}

type fakeServiceController struct {
	available bool
	installed bool
	started   bool
	removed   bool
}

func (s *fakeServiceController) Available() bool { return s.available }

func (s *fakeServiceController) Install(_ string, _ Layout) (string, error) {
	s.installed = true
	return "fake user service installed", nil
}

func (s *fakeServiceController) Start() error {
	s.started = true
	return nil
}

func (s *fakeServiceController) Stop() error {
	s.started = false
	return nil
}

func (s *fakeServiceController) Remove(_ Layout) (string, error) {
	s.installed = false
	s.started = false
	s.removed = true
	return "fake user service removed", nil
}

func (s *fakeServiceController) Status(_ Layout) (ServiceStatus, string, string) {
	if !s.installed {
		return ServiceNotInstalled, "fake", ""
	}
	if s.started {
		return ServiceInstalledRunning, "fake running", "active"
	}
	return ServiceInstalledStopped, "fake stopped", "inactive"
}

type fakeProcessController struct {
	alive             map[int]bool
	unidentified      map[int]bool
	argv              map[int][]string
	serverStopSignals []int
	supStopSignals    []int
	killed            []int
	detachedStarted   bool
	onServerStop      func()
}

func (p *fakeProcessController) State(pid int, identity processIdentity) processState {
	argv, readable := p.argv[pid]
	switch {
	case readable && !identity.matches(argv):
		return processGone
	case !p.alive[pid]:
		return processGone
	case p.unidentified[pid]:
		return processUnidentified
	default:
		return processOurs
	}
}

func (p *fakeProcessController) SignalServerStop(pid int) error {
	p.serverStopSignals = append(p.serverStopSignals, pid)
	delete(p.alive, pid)
	if p.onServerStop != nil {
		p.onServerStop()
	}
	return nil
}

func (p *fakeProcessController) SignalSupervisorStop(pid int) error {
	p.supStopSignals = append(p.supStopSignals, pid)
	delete(p.alive, pid)
	return nil
}

func (p *fakeProcessController) ForceKill(pid int) error {
	p.killed = append(p.killed, pid)
	delete(p.alive, pid)
	return nil
}

func (p *fakeProcessController) StartDetachedSupervisor(_, _, _ string) (int, error) {
	p.detachedStarted = true
	p.alive[5151] = true
	return 5151, nil
}

func buildSignedFeedFixtures(t *testing.T) (map[string][]byte, map[string]ed25519.PublicKey) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	pubB64 := base64.StdEncoding.EncodeToString(pub)
	kid := KeyID(pub)

	tmp := t.TempDir()
	bundlePath := filepath.Join(tmp, "odea-server-1.6.0-linux-amd64.tar.gz")
	writeTarGzFixture(t, bundlePath, []tarFixtureEntry{
		{name: "odea-server", body: "fake-server-bin", mode: 0o755},
		{name: "odea", body: "fake-conn-bin", mode: 0o755},
		{name: "web/index.html", body: "<html>odea</html>", mode: 0o644},
	})
	bundleRaw, err := os.ReadFile(bundlePath)
	if err != nil {
		t.Fatalf("read bundle: %v", err)
	}
	bundleSum := sha256.Sum256(bundleRaw)
	bundleSHA := hex.EncodeToString(bundleSum[:])

	pgPath := filepath.Join(tmp, "odea-pg-17.12-linux-amd64.tar.gz")
	writeTarGzFixture(t, pgPath, []tarFixtureEntry{
		{name: "bin/postgres", body: "pg", mode: 0o755},
		{name: "bin/initdb", body: "initdb", mode: 0o755},
		{name: "bin/pg_ctl", body: "pg_ctl", mode: 0o755},
		{name: "bin/pg_isready", body: "pg_isready", mode: 0o755},
		{name: "bin/psql", body: "psql", mode: 0o755},
		{name: "lib/libpq.so.5.17", body: "libpq", mode: 0o755},
		{name: "lib/libpq.so.5", typeflag: 50, linkname: "libpq.so.5.17"},
	})
	pgRaw, err := os.ReadFile(pgPath)
	if err != nil {
		t.Fatalf("read pg: %v", err)
	}
	pgSum := sha256.Sum256(pgRaw)
	pgSHA := hex.EncodeToString(pgSum[:])

	relDoc := ReleaseManifest{
		Format: 1, Kind: "odea-release", Version: "1.6.0", ReleaseTag: "v1.6.0", PublishedAt: "2027-01-02T12:00:00Z",
		Signing: ManifestSigning{Algorithm: "ed25519", KeyID: kid, PublicKey: pubB64},
		ServerBundles: map[string]ArtifactEntry{
			"linux-amd64": {Filename: "odea-server-1.6.0-linux-amd64.tar.gz", SHA256: bundleSHA, Size: int64(len(bundleRaw))},
		},
		PostgreSQL: releasePostgresSection{
			Version: "17.12", ReleaseTag: "postgresql-17.12-1",
			Targets: map[string]releasePostgresTarget{
				"linux-amd64": {Filename: "odea-pg-17.12-linux-amd64.tar.gz", SHA256: pgSHA},
			},
		},
	}
	relBytes, relSig := makeSignedManifestFixture(t, priv, pub, relDoc)

	pgDoc := PostgresManifest{
		Format: 1, Kind: "postgresql", ReleaseTag: "postgresql-17.12-1", PublishedAt: "2027-01-02T12:00:00Z",
		Signing:    ManifestSigning{Algorithm: "ed25519", KeyID: kid, PublicKey: pubB64},
		PostgreSQL: pgManifestSource{Version: "17.12", SourceURL: "https://ftp.postgresql.org/pub/source/v17.12/postgresql-17.12.tar.bz2", SourceSHA256: strings.Repeat("d", 64)},
		Artifacts: map[string]ArtifactEntry{
			"linux-amd64": {Filename: "odea-pg-17.12-linux-amd64.tar.gz", SHA256: pgSHA, Size: int64(len(pgRaw))},
		},
	}
	pgBytes, pgSig := makeSignedManifestFixture(t, priv, pub, pgDoc)

	files := map[string][]byte{
		"/latest/download/release-manifest.json":                        relBytes,
		"/latest/download/release-manifest.json.sig":                    []byte(relSig),
		"/download/v1.6.0/odea-server-1.6.0-linux-amd64.tar.gz":         bundleRaw,
		"/download/postgresql-17.12-1/postgresql-manifest.json":         pgBytes,
		"/download/postgresql-17.12-1/postgresql-manifest.json.sig":     []byte(pgSig),
		"/download/postgresql-17.12-1/odea-pg-17.12-linux-amd64.tar.gz": pgRaw,
	}
	return files, map[string]ed25519.PublicKey{kid: pub}
}

func TestManagerInstallRefusesFloorKeyAndPortBeforeWriting(t *testing.T) {
	home := shortHome(t)
	root := DefaultRootDir(home)
	httpCalls := 0
	client := NewReleaseHTTPClient(roundTripFunc(func(req *http.Request) (*http.Response, error) {
		httpCalls++
		return &http.Response{StatusCode: http.StatusNotFound, Body: io.NopCloser(strings.NewReader("")), Request: req}, nil
	}), 0)

	mgr := NewManager(Dependencies{
		GOOS:       "linux",
		GOARCH:     "amd64",
		RootDir:    root,
		HTTPClient: client,
		Ports:      fakePortChecker{busyAddr: "127.0.0.1:7820"},
		ProbeHost: func() HostFacts {
			return HostFacts{GOOS: "linux", GOARCH: "amd64", Is64Bit: true, KernelVersion: "6.8.0", GlibcVersion: "2.27"}
		},
	})
	if err := mgr.Install(context.Background(), InstallOptions{ReleaseURL: "http://127.0.0.1:19999"}); err == nil {
		t.Fatal("expected OS floor refusal")
	}
	if _, err := os.Stat(root); !os.IsNotExist(err) {
		t.Fatal("floor refusal must not create ~/.odea-server")
	}
	if httpCalls != 0 {
		t.Fatalf("floor refusal made %d HTTP calls, want 0", httpCalls)
	}

	mgr.Deps.ProbeHost = func() HostFacts {
		return HostFacts{GOOS: "linux", GOARCH: "amd64", Is64Bit: true, KernelVersion: "6.8.0", GlibcVersion: "2.39"}
	}
	shippedKey := ReleaseSigningPublicKey
	t.Cleanup(func() { ReleaseSigningPublicKey = shippedKey })
	ReleaseSigningPublicKey = ""
	if err := mgr.Install(context.Background(), InstallOptions{ReleaseURL: "http://127.0.0.1:19999"}); err == nil || !strings.Contains(err.Error(), "no release signing public key") {
		t.Fatalf("expected fail-closed refusal when no signing key configured, got %v", err)
	}
	if _, err := os.Stat(root); !os.IsNotExist(err) {
		t.Fatal("missing key refusal must not create ~/.odea-server")
	}

	_, trusted := buildSignedFeedFixtures(t)
	if err := mgr.Install(context.Background(), InstallOptions{ReleaseURL: "http://127.0.0.1:19999", TrustedKeys: trusted}); err == nil || !strings.Contains(err.Error(), "already in use") {
		t.Fatalf("expected occupied-port refusal, got %v", err)
	}
	if _, err := os.Stat(root); !os.IsNotExist(err) {
		t.Fatal("occupied-port refusal must not create ~/.odea-server")
	}
	if httpCalls != 0 {
		t.Fatalf("pre-flight refusals made %d HTTP calls, want 0", httpCalls)
	}
}

func TestManagerLifecycleInstallOrphanRecoveryAndUninstall(t *testing.T) {
	home := shortHome(t)
	connectorDir := filepath.Join(home, ".odea")
	if err := os.MkdirAll(connectorDir, 0o700); err != nil {
		t.Fatalf("mkdir .odea: %v", err)
	}
	sentinelToken := filepath.Join(connectorDir, "token")
	if err := os.WriteFile(sentinelToken, []byte("enrolled-elsewhere-token"), 0o600); err != nil {
		t.Fatalf("write sentinel: %v", err)
	}

	root := DefaultRootDir(home)
	layout := NewLayout(root, "linux")
	files, trusted := buildSignedFeedFixtures(t)
	alive := map[int]bool{}
	runner := &fakeCommandRunner{pgDir: layout.PGDataDir, alive: alive}
	svc := &fakeServiceController{available: true}
	procs := &fakeProcessController{alive: alive}
	isHealthy := false

	client := NewReleaseHTTPClient(roundTripFunc(func(req *http.Request) (*http.Response, error) {
		body, ok := files[req.URL.Path]
		if !ok {
			return &http.Response{StatusCode: http.StatusNotFound, Body: io.NopCloser(strings.NewReader("not found")), Request: req}, nil
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(body)), Request: req}, nil
	}), 0)

	mgr := NewManager(Dependencies{
		GOOS:       "linux",
		GOARCH:     "amd64",
		RootDir:    root,
		HTTPClient: client,
		Runner:     runner,
		Ports:      fakePortChecker{},
		Service:    svc,
		Processes:  procs,
		ProbeHost: func() HostFacts {
			return HostFacts{GOOS: "linux", GOARCH: "amd64", Is64Bit: true, KernelVersion: "6.8.0", GlibcVersion: "2.39"}
		},
		WaitStep: func(_ context.Context, _ time.Duration) error { return nil },
		ProbeHealth: func(_ context.Context, _ string) (bool, bool) {
			if svc.started || procs.detachedStarted {
				return true, true
			}
			return isHealthy, isHealthy
		},
	})

	var installOut bytes.Buffer
	err := mgr.Install(context.Background(), InstallOptions{
		Port:        7820,
		ReleaseURL:  "http://127.0.0.1:18080",
		TrustedKeys: trusted,
		Output:      &installOut,
	})
	if err != nil {
		t.Fatalf("Install failed: %v", err)
	}
	if !svc.installed || !svc.started {
		t.Fatalf("expected user service installed and started, got %+v", svc)
	}

	sec, err := LoadServerSecrets(layout.SecretsPath)
	if err != nil {
		t.Fatalf("LoadServerSecrets: %v", err)
	}
	for _, call := range runner.calls {
		joinedArgs := strings.Join(call.args, " ")
		if strings.Contains(joinedArgs, sec.PGAdminPassword) || strings.Contains(joinedArgs, sec.PGAppPassword) || strings.Contains(joinedArgs, sec.SecretKey) {
			t.Fatalf("secret leaked in command argv for %s: %v", call.name, call.args)
		}
	}

	_ = writePIDFile(layout.SupervisorPIDPath, 9001)
	_ = writePIDFile(layout.ServerPIDPath, 9002)
	alive[9001] = true
	alive[9002] = true
	alive[4242] = true
	_ = os.WriteFile(filepath.Join(layout.PGDataDir, "postmaster.pid"), []byte("4242\n"), 0o600)

	runningStatus := mgr.Status(context.Background())
	if runningStatus.State != StateRunning || !runningStatus.Healthy || runningStatus.PostgresPID != 4242 {
		t.Fatalf("unexpected running status: %+v", runningStatus)
	}

	if err := mgr.Stop(context.Background(), io.Discard); err != nil {
		t.Fatalf("Stop failed: %v", err)
	}
	if len(procs.supStopSignals) == 0 || len(procs.serverStopSignals) == 0 {
		t.Fatalf("expected graceful stop signals for supervisor and server, got sup=%v srv=%v", procs.supStopSignals, procs.serverStopSignals)
	}

	_ = writePIDFile(layout.ServerPIDPath, 9010)
	_ = os.WriteFile(filepath.Join(layout.PGDataDir, "postmaster.pid"), []byte("4242\n"), 0o600)
	alive[9010] = true
	alive[4242] = true
	if err := mgr.Start(context.Background(), io.Discard); err != nil {
		t.Fatalf("Start with orphan processes failed: %v", err)
	}
	if alive[9010] {
		t.Fatal("expected orphan server PID 9010 to be stopped before start")
	}

	attachmentFile := filepath.Join(layout.AttachmentsDir, "sample.bin")
	if err := os.WriteFile(attachmentFile, []byte("attachment-data"), 0o600); err != nil {
		t.Fatalf("write attachment fixture: %v", err)
	}
	if err := mgr.Uninstall(context.Background(), UninstallOptions{Purge: false, Output: io.Discard}); err != nil {
		t.Fatalf("Uninstall preserve failed: %v", err)
	}
	if _, err := os.Stat(layout.ServerBinary); !os.IsNotExist(err) {
		t.Fatal("expected server binary removed on uninstall")
	}
	for _, preserved := range []string{layout.PGDataDir, attachmentFile, layout.ConfigPath, layout.SecretsPath} {
		if _, err := os.Stat(preserved); err != nil {
			t.Fatalf("expected %s preserved on uninstall without --purge: %v", preserved, err)
		}
	}

	if err := mgr.Uninstall(context.Background(), UninstallOptions{Purge: true, Output: io.Discard}); err != nil {
		t.Fatalf("Uninstall purge failed: %v", err)
	}
	if _, err := os.Stat(root); !os.IsNotExist(err) {
		t.Fatal("expected ~/.odea-server completely removed on uninstall --purge")
	}
	gotSentinel, err := os.ReadFile(sentinelToken)
	if err != nil || string(gotSentinel) != "enrolled-elsewhere-token" {
		t.Fatalf("~/.odea sentinel was disturbed: %q (%v)", string(gotSentinel), err)
	}
}
