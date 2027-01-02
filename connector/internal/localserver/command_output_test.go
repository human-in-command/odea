package localserver

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type failingCommandRunner struct{ output string }

func (r failingCommandRunner) Run(context.Context, string, []string, []string, string) (string, error) {
	return r.output, errors.New("exit status 3")
}

func TestPsqlErrorsNeverShowPasswords(t *testing.T) {
	sec, err := GenerateServerSecrets(nil)
	if err != nil {
		t.Fatalf("GenerateServerSecrets: %v", err)
	}
	output := "ERROR: role problem\nadmin " + sec.PGAdminPassword + "\nLINE 1: ... PASSWORD '" + sec.PGAppPassword + "'\nLINE 2: ..." + sec.PGAppPassword[:20] + "..."
	controller := PostgresController{Runner: failingCommandRunner{output: output}}
	err = controller.runAdminSQL(context.Background(), NewLayout(t.TempDir(), "linux"), ServerConfig{}, sec, "odea", "SELECT 1")
	if err == nil {
		t.Fatal("expected the psql failure to be returned")
	}
	for _, leak := range []string{sec.PGAdminPassword, sec.PGAppPassword, sec.PGAppPassword[:20]} {
		if strings.Contains(err.Error(), leak) {
			t.Fatalf("password visible in %q", err)
		}
	}
	if !strings.Contains(err.Error(), "role problem") {
		t.Fatalf("the useful part of the error is lost: %q", err)
	}
}

func TestCommandOutputStaysInItsFolderAndIsBounded(t *testing.T) {
	outPath := filepath.Join(t.TempDir(), "sample.out")
	content := strings.Repeat("x", maxCommandOutputBytes) + "last line\n"
	if err := os.WriteFile(outPath, []byte(content), 0o600); err != nil {
		t.Fatalf("write sample: %v", err)
	}
	outFile, err := os.Open(outPath)
	if err != nil {
		t.Fatalf("open sample: %v", err)
	}
	defer func() { _ = outFile.Close() }()
	if tail := readOutputTail(outFile); len(tail) > maxCommandOutputBytes || !strings.HasSuffix(tail, "last line") {
		t.Fatalf("tail has %d bytes and ends with %q", len(tail), tail[len(tail)-10:])
	}

	tmpDir := filepath.Join(t.TempDir(), "missing", "tmp")
	if _, err := NewCommandRunner(tmpDir).Run(context.Background(), filepath.Join(tmpDir, "absent-program"), nil, nil, ""); err == nil {
		t.Fatal("expected a missing program to fail")
	}
	entries, err := os.ReadDir(tmpDir)
	if err != nil || len(entries) != 0 {
		t.Fatalf("expected an existing and empty output folder, got %v, %v", entries, err)
	}
}
