package state

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestPaths(t *testing.T) {
	c := For("/home/x", "linux")
	if c.Binary != filepath.Join("/home/x", ".odea", "bin", "odea") || c.Socket != filepath.Join("/home/x", ".odea", "run", "odea.sock") {
		t.Errorf("%+v", c)
	}
	if w := For("/home/x", "windows"); !strings.HasSuffix(w.Binary, "odea.exe") || !strings.HasSuffix(w.Previous, "odea.exe.precedent") {
		t.Errorf("%+v", w)
	}
	if err := c.CheckSocket("darwin"); err != nil {
		t.Error(err)
	}
	long := For("/"+strings.Repeat("d", 90), "darwin")
	if err := long.CheckSocket("darwin"); err != ErrSocketTooLong {
		t.Errorf("%d octets acceptés sous macOS", len(long.Socket))
	}
}

func TestExistingTokenFallback(t *testing.T) {
	home := t.TempDir()
	c := For(home, "linux")
	if err := os.MkdirAll(c.Folder, 0o700); err != nil {
		t.Fatal(err)
	}
	// Neither exists -> canonical ~/.odea/token.
	if got := c.ExistingToken(); got != c.Token || filepath.Base(got) != "token" {
		t.Fatalf("neither exists: got %q, want %q", got, c.Token)
	}
	// Only legacy ~/.odea/jeton exists -> falls back transparently.
	if err := os.WriteFile(c.LegacyToken, []byte("agora2-legacy\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := c.ExistingToken(); got != c.LegacyToken {
		t.Fatalf("legacy only: got %q, want %q", got, c.LegacyToken)
	}
	// Both exist -> canonical ~/.odea/token wins.
	if err := os.WriteFile(c.Token, []byte("agora2-new\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := c.ExistingToken(); got != c.Token {
		t.Fatalf("both exist: got %q, want %q", got, c.Token)
	}
}

func TestLegacyDirFallback(t *testing.T) {
	home := t.TempDir()
	base := filepath.Join(home, ".odea")
	if err := os.MkdirAll(base, 0o700); err != nil {
		t.Fatal(err)
	}

	// Fresh install -> canonical English directory names.
	fresh := For(home, "linux")
	if fresh.State != filepath.Join(base, "state") ||
		fresh.Deliveries != filepath.Join(base, "state", "livraisons.json") ||
		fresh.Update != filepath.Join(base, "state", "maj.json") ||
		fresh.Lock != filepath.Join(base, "state", "connecteur.lock") ||
		fresh.Catalog != filepath.Join(base, "state", "catalog.json") ||
		fresh.Secrets != filepath.Join(base, "state", "session_secrets.json") ||
		fresh.Journal != filepath.Join(base, "logs", "odea.log") ||
		fresh.Backups != filepath.Join(base, "backups") {
		t.Fatalf("fresh paths = %+v", fresh)
	}

	// Existing host with legacy French directories -> transparent fallback.
	for _, legacy := range []string{"etat", "journal", "sauvegardes"} {
		if err := os.MkdirAll(filepath.Join(base, legacy), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	migrated := For(home, "linux")
	if migrated.State != filepath.Join(base, "etat") ||
		migrated.Deliveries != filepath.Join(base, "etat", "livraisons.json") ||
		migrated.Update != filepath.Join(base, "etat", "maj.json") ||
		migrated.Lock != filepath.Join(base, "etat", "connecteur.lock") ||
		migrated.Catalog != filepath.Join(base, "etat", "catalog.json") ||
		migrated.Secrets != filepath.Join(base, "etat", "session_secrets.json") ||
		migrated.Journal != filepath.Join(base, "journal", "odea.log") ||
		migrated.Backups != filepath.Join(base, "sauvegardes") {
		t.Fatalf("legacy fallback paths = %+v", migrated)
	}

	// Once canonical directories exist, they take precedence over legacy ones.
	for _, canonical := range []string{"state", "logs", "backups"} {
		if err := os.MkdirAll(filepath.Join(base, canonical), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	both := For(home, "linux")
	if both.State != filepath.Join(base, "state") ||
		both.Journal != filepath.Join(base, "logs", "odea.log") ||
		both.Backups != filepath.Join(base, "backups") {
		t.Fatalf("canonical precedence paths = %+v", both)
	}
}

func TestHereGuardUnderTesting(t *testing.T) {
	// Default (non-temp) HOME must be redirected to a process-private temp dir.
	t.Setenv("HOME", "/nonexistent-real-home")
	t.Setenv("USERPROFILE", "/nonexistent-real-home")
	got, err := Here()
	if err != nil {
		t.Fatalf("Here() error: %v", err)
	}
	if strings.HasPrefix(got.Folder, "/nonexistent-real-home") {
		t.Fatalf("Here() returned real home %q under testing", got.Folder)
	}
	if !underTempDir(got.Folder) {
		t.Fatalf("Here().Folder = %q, want under temp dir %q", got.Folder, os.TempDir())
	}

	// Explicit temporary HOME set by a test must be respected.
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("USERPROFILE", tmpHome)
	gotTmp, err := Here()
	if err != nil {
		t.Fatalf("Here() with temp HOME error: %v", err)
	}
	want := filepath.Join(tmpHome, ".odea")
	if gotTmp.Folder != want {
		t.Fatalf("Here().Folder = %q, want %q", gotTmp.Folder, want)
	}
}

func TestHereGuardFailsClosedOnMkdirTempError(t *testing.T) {
	prevDir, prevErr := testHomeDir, testHomeErr
	testHomeOnce = sync.Once{}
	testHomeDir = ""
	testHomeErr = nil
	t.Cleanup(func() {
		testHomeOnce = sync.Once{}
		testHomeDir = prevDir
		testHomeErr = prevErr
	})

	badTmp := filepath.Join(t.TempDir(), "missing", "nested")
	t.Setenv("TMPDIR", badTmp)
	t.Setenv("TMP", badTmp)
	t.Setenv("TEMP", badTmp)
	t.Setenv("HOME", "/nonexistent-real-home")
	t.Setenv("USERPROFILE", "/nonexistent-real-home")

	if _, err := Here(); err == nil {
		t.Fatal("Here() succeeded when MkdirTemp failed, want error")
	}
}
