// Package testpg manages a single shared PostgreSQL 17 Docker container per
// test package process. On first use, it applies all embedded Odea SQL
// migrations once into a template database and clones fresh isolated databases
// for each test in a few milliseconds.
package testpg

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"odea/server/internal/adapters/postgres"
)

const (
	defaultImage    = "postgres:17-alpine"
	defaultUser     = "agora"
	defaultPassword = "agora_test_pw"
	defaultAdminDB  = "postgres"
)

type sharedServer struct {
	initOnce    sync.Once
	milestoneMu sync.Mutex
	mu          sync.Mutex

	containerID        string
	external           bool
	adminBaseURL       *url.URL
	templateName       string
	milestoneTemplates map[int]string
	skipReason         string
	initErr            error
	dbSeq              atomic.Int64
	closed             bool
}

var global sharedServer

func RunTestMain(m *testing.M) {
	code := m.Run()
	Close()
	os.Exit(code)
}

// Close tears down the shared PostgreSQL container (if one was started) or
// drops the temporary template database when running against an external
// ODEA_TEST_POSTGRES_DSN server. It is safe to call multiple times.
func Close() {
	global.milestoneMu.Lock()
	defer global.milestoneMu.Unlock()
	global.mu.Lock()
	defer global.mu.Unlock()
	if global.closed {
		return
	}
	global.closed = true

	if global.containerID != "" {
		_ = exec.Command("docker", "rm", "-fv", global.containerID).Run()
		global.containerID = ""
		return
	}

	if global.external && global.adminBaseURL != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if conn, err := pgx.Connect(ctx, global.dsnForDB(defaultAdminDB)); err == nil {
			dropTemplate := func(name string) {
				if name == "" {
					return
				}
				_, _ = conn.Exec(ctx, fmt.Sprintf(`ALTER DATABASE %q WITH IS_TEMPLATE false`, name))
				_, _ = conn.Exec(ctx, fmt.Sprintf(`DROP DATABASE IF EXISTS %q WITH (FORCE)`, name))
			}
			for _, idx := range sortedMilestoneKeysDesc(global.milestoneTemplates) {
				dropTemplate(global.milestoneTemplates[idx])
			}
			dropTemplate(global.templateName)
			_ = conn.Close(ctx)
		}
	}
}

// NewDatabase creates a fresh isolated PostgreSQL database cloned from the
// pre-migrated template database and returns a connected *pgxpool.Pool.
// When testing.Short() is true, the test is skipped without starting Docker.
func NewDatabase(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool, _ := NewDatabaseWithDSN(t)
	return pool
}

func NewDatabaseWithDSN(t *testing.T) (*pgxpool.Pool, string) {
	t.Helper()
	return newDatabase(t, true)
}

// NewEmptyDatabase creates a fresh unmigrated PostgreSQL database on the
// shared server and returns both the connected *pgxpool.Pool and its DSN.
// Use this for tests that exercise migration logic from a clean schema.
func NewEmptyDatabase(t *testing.T) (*pgxpool.Pool, string) {
	t.Helper()
	return newDatabase(t, false)
}

func ensureServerReady(tst *testing.T) {
	tst.Helper()
	if testing.Short() {
		tst.Skip("skipping PostgreSQL integration test in -short mode")
	}
	if os.Getenv("ODEA_TEST_PG_SKIP") == "1" {
		tst.Skip("skipping PostgreSQL integration test: ODEA_TEST_PG_SKIP=1")
	}

	global.ensureStarted()
	if global.skipReason != "" {
		SkipOrFatal(tst, "%s", global.skipReason)
	}
	if global.initErr != nil {
		tst.Fatalf("testpg: shared PostgreSQL initialization failed: %v", global.initErr)
	}
}

func newDatabase(t *testing.T, migrated bool) (*pgxpool.Pool, string) {
	t.Helper()
	ensureServerReady(t)

	dbName := fmt.Sprintf("test_%d_%d", os.Getpid(), global.dbSeq.Add(1))

	if err := global.createDatabase(dbName, migrated); err != nil {
		t.Fatalf("testpg: create database %s: %v", dbName, err)
	}

	dsn := global.dsnForDB(dbName)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	pool, err := postgres.NewPool(ctx, dsn)
	if err != nil {
		global.dropDatabase(dbName)
		t.Fatalf("testpg: connect pool for %s: %v", dbName, err)
	}

	t.Cleanup(func() {
		pool.Close()
		global.dropDatabase(dbName)
	})

	return pool, dsn
}

func (s *sharedServer) ensureStarted() {
	s.initOnce.Do(func() {
		if dsn := strings.TrimSpace(os.Getenv("ODEA_TEST_POSTGRES_DSN")); dsn != "" {
			s.initExternal(dsn)
			return
		}
		s.initDocker()
	})
}

func (s *sharedServer) initExternal(rawDSN string) {
	u, err := url.Parse(rawDSN)
	if err != nil {
		s.initErr = fmt.Errorf("parse ODEA_TEST_POSTGRES_DSN: %w", err)
		return
	}
	s.external = true
	s.adminBaseURL = u
	s.templateName = fmt.Sprintf("template_agora_%d", os.Getpid())

	if err := s.waitReady(15 * time.Second); err != nil {
		s.initErr = fmt.Errorf("external postgres not ready: %w", err)
		return
	}
	if err := s.prepareTemplate(); err != nil {
		s.initErr = fmt.Errorf("prepare template database: %w", err)
		return
	}
}

func (s *sharedServer) initDocker() {
	if _, err := exec.LookPath("docker"); err != nil {
		s.skipReason = "PostgreSQL integration test: docker not found"
		return
	}
	if err := exec.Command("docker", "info").Run(); err != nil {
		s.skipReason = fmt.Sprintf("PostgreSQL integration test: docker unavailable: %v", err)
		return
	}

	image := strings.TrimSpace(os.Getenv("ODEA_TEST_POSTGRES_IMAGE"))
	if image == "" {
		image = defaultImage
	}

	cmd := exec.Command(
		"docker", "run", "--rm", "-d",
		"-p", "127.0.0.1::5432",
		"-e", "POSTGRES_USER="+defaultUser,
		"-e", "POSTGRES_PASSWORD="+defaultPassword,
		"-e", "POSTGRES_DB="+defaultAdminDB,
		"--tmpfs", "/var/lib/postgresql/data:rw,noexec,nosuid,size=512m",
		image,
		"-c", "fsync=off",
		"-c", "synchronous_commit=off",
		"-c", "full_page_writes=off",
		"-c", "max_connections=300",
	)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		s.skipReason = fmt.Sprintf("PostgreSQL integration test: failed to start %s container: %v (stderr: %s)", image, err, strings.TrimSpace(stderr.String()))
		return
	}

	containerID := LastNonEmptyLine(stdout.String())
	if containerID == "" {
		s.initErr = fmt.Errorf("docker run produced no container ID (stdout: %q, stderr: %q)", stdout.String(), stderr.String())
		return
	}
	s.containerID = containerID

	portOut, err := exec.Command("docker", "port", containerID, "5432/tcp").CombinedOutput()
	if err != nil {
		_ = exec.Command("docker", "rm", "-fv", containerID).Run()
		s.containerID = ""
		s.initErr = fmt.Errorf("docker port 5432/tcp: %w (%s)", err, strings.TrimSpace(string(portOut)))
		return
	}

	hostPort := firstMappedAddr(string(portOut))
	if hostPort == "" {
		_ = exec.Command("docker", "rm", "-fv", containerID).Run()
		s.containerID = ""
		s.initErr = fmt.Errorf("could not parse docker port output: %q", string(portOut))
		return
	}

	baseDSN := fmt.Sprintf("postgres://%s:%s@%s/%s?sslmode=disable", defaultUser, defaultPassword, hostPort, defaultAdminDB)
	u, err := url.Parse(baseDSN)
	if err != nil {
		_ = exec.Command("docker", "rm", "-fv", containerID).Run()
		s.containerID = ""
		s.initErr = fmt.Errorf("parse base DSN: %w", err)
		return
	}
	s.adminBaseURL = u
	s.templateName = "template_agora"

	if err := s.waitReady(30 * time.Second); err != nil {
		_ = exec.Command("docker", "rm", "-fv", containerID).Run()
		s.containerID = ""
		s.initErr = fmt.Errorf("postgres container did not become ready at %s: %w", hostPort, err)
		return
	}

	if err := s.prepareTemplate(); err != nil {
		_ = exec.Command("docker", "rm", "-fv", containerID).Run()
		s.containerID = ""
		s.initErr = fmt.Errorf("prepare template database: %w", err)
		return
	}
}

func (s *sharedServer) dsnForDB(dbName string) string {
	clone := *s.adminBaseURL
	clone.Path = "/" + dbName
	return clone.String()
}

func (s *sharedServer) waitReady(timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	adminDSN := s.dsnForDB(defaultAdminDB)
	var lastErr error
	for time.Now().Before(deadline) {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		conn, err := pgx.Connect(ctx, adminDSN)
		if err == nil {
			err = conn.Ping(ctx)
			_ = conn.Close(ctx)
		}
		cancel()
		if err == nil {
			return nil
		}
		lastErr = err
		time.Sleep(150 * time.Millisecond)
	}
	return lastErr
}

func (s *sharedServer) prepareTemplate() error {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	adminConn, err := pgx.Connect(ctx, s.dsnForDB(defaultAdminDB))
	if err != nil {
		return fmt.Errorf("connect admin db: %w", err)
	}
	defer func() { _ = adminConn.Close(ctx) }()

	// Drop any leftover template (only possible on an external server).
	_, _ = adminConn.Exec(ctx, fmt.Sprintf(`ALTER DATABASE %q WITH IS_TEMPLATE false`, s.templateName))
	_, _ = adminConn.Exec(ctx, fmt.Sprintf(`DROP DATABASE IF EXISTS %q WITH (FORCE)`, s.templateName))

	if _, err := adminConn.Exec(ctx, fmt.Sprintf(`CREATE DATABASE %q`, s.templateName)); err != nil {
		return fmt.Errorf("create template db %s: %w", s.templateName, err)
	}

	tmplPool, err := postgres.NewPool(ctx, s.dsnForDB(s.templateName))
	if err != nil {
		return fmt.Errorf("connect template db %s: %w", s.templateName, err)
	}
	migErr := postgres.Migrate(ctx, tmplPool)
	tmplPool.Close()
	if migErr != nil {
		return fmt.Errorf("migrate template db %s: %w", s.templateName, migErr)
	}

	// Ensure no lingering sessions remain attached to the template database
	// before marking it as a template for fast cloning.
	_, _ = adminConn.Exec(ctx,
		`SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = $1 AND pid <> pg_backend_pid()`,
		s.templateName,
	)
	if _, err := adminConn.Exec(ctx, fmt.Sprintf(`ALTER DATABASE %q WITH IS_TEMPLATE true`, s.templateName)); err != nil {
		return fmt.Errorf("mark %s as template: %w", s.templateName, err)
	}

	return nil
}

func (s *sharedServer) createDatabase(dbName string, migrated bool) error {
	sourceTemplate := ""
	if migrated {
		sourceTemplate = s.templateName
	}
	return s.createDatabaseFromTemplate(dbName, sourceTemplate)
}

func (srv *sharedServer) createDatabaseFromTemplate(dbName, sourceTemplate string) error {
	srv.mu.Lock()
	defer srv.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	conn, err := pgx.Connect(ctx, srv.dsnForDB(defaultAdminDB))
	if err != nil {
		return fmt.Errorf("connect admin db: %w", err)
	}
	defer func() { _ = conn.Close(ctx) }()

	var stmt string
	if sourceTemplate != "" {
		stmt = fmt.Sprintf(`CREATE DATABASE %q TEMPLATE %q`, dbName, sourceTemplate)
	} else {
		stmt = fmt.Sprintf(`CREATE DATABASE %q`, dbName)
	}

	var lastErr error
	for attempt := 0; attempt < 20; attempt++ {
		_, err = conn.Exec(ctx, stmt)
		if err == nil {
			return nil
		}
		lastErr = err
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "55006" {
			time.Sleep(50 * time.Millisecond)
			continue
		}
		return err
	}
	return lastErr
}

func (s *sharedServer) dropDatabase(dbName string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	conn, err := pgx.Connect(ctx, s.dsnForDB(defaultAdminDB))
	if err != nil {
		return
	}
	defer func() { _ = conn.Close(ctx) }()

	_, _ = conn.Exec(ctx, fmt.Sprintf(`DROP DATABASE IF EXISTS %q WITH (FORCE)`, dbName))
}

func firstMappedAddr(portOutput string) string {
	for _, line := range strings.Split(portOutput, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		host, port, err := net.SplitHostPort(line)
		if err != nil {
			continue
		}
		if host == "0.0.0.0" || host == "::" {
			host = "127.0.0.1"
		}
		return net.JoinHostPort(host, port)
	}
	return ""
}

type infraTB interface {
	Helper()
	Skipf(format string, args ...any)
	Fatalf(format string, args ...any)
}

func SkipOrFatal(t testing.TB, format string, args ...any) {
	t.Helper()
	skipOrFatal(t, format, args...)
}

func skipOrFatal(tb infraTB, format string, args ...any) {
	tb.Helper()
	if strings.TrimSpace(os.Getenv("CI")) != "" {
		tb.Fatalf(format, args...)
		return
	}
	tb.Skipf(format, args...)
}

// LastNonEmptyLine returns the last trimmed non-empty line from out, or "".
// Used to extract the container ID from docker run stdout when pull progress
// or warnings precede it.
func LastNonEmptyLine(out string) string {
	last := ""
	for _, line := range strings.Split(out, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			last = line
		}
	}
	return last
}

func DockerLogs(containerID string) string {
	if strings.TrimSpace(containerID) == "" {
		return ""
	}
	out, err := exec.Command("docker", "logs", containerID).CombinedOutput()
	if err != nil && len(out) == 0 {
		return fmt.Sprintf("(docker logs error: %v)", err)
	}
	return strings.TrimSpace(string(out))
}
