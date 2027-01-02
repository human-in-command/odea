package claude

// A proof that lands late, or in another transcript of the same conversation, is confirmed by the
// bounded recheck; a socket that vanished with its session is "session ended", not a delivery failure.

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"odea/connector/internal/contract"
)

func shortConfirmation(t *testing.T, first, recheck time.Duration) {
	t.Helper()
	step, timeout, rstep, r := confirmationStep, confirmationTimeout, confirmationRecheckStep, confirmationRecheck
	confirmationStep, confirmationTimeout = 5*time.Millisecond, first
	confirmationRecheckStep, confirmationRecheck = 10*time.Millisecond, recheck
	t.Cleanup(func() {
		confirmationStep, confirmationTimeout, confirmationRecheckStep, confirmationRecheck = step, timeout, rstep, r
	})
}

func transcriptIn(t *testing.T, b *bench, project, key, content string) string {
	t.Helper()
	d := filepath.Join(b.c.root, "projects", project)
	if err := os.MkdirAll(d, 0o755); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(d, key+".jsonl")
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestDeliveryConfirmedOnRecheck(t *testing.T) {
	shortConfirmation(t, 30*time.Millisecond, 3*time.Second)
	b := newBench(t)
	first := transcriptIn(t, b, "-a", "cse_late", "{\"type\":\"permission-mode\"}\n")
	l := b.delivery("cse_late", "")
	marker := "a plain ascii message from agora"
	before := transcriptSizes(b.c.transcriptPaths("cse_late"))
	transcriptIn(t, b, "-b", "cse_late", "{\"type\":\"queue-operation\",\"content\":\""+marker+"\"}\n")
	if err := l.waitProof(before, marker); err != nil {
		t.Fatalf("late proof in another transcript: %v", err)
	}
	if _, ok := before[first]; !ok || len(before) != 1 {
		t.Errorf("sizes before the write: %v", before)
	}
}

func TestDeliveryUnconfirmedAfterBoundedRecheck(t *testing.T) {
	shortConfirmation(t, 20*time.Millisecond, 100*time.Millisecond)
	b := newBench(t)
	transcriptIn(t, b, "-a", "cse_held", "{\"type\":\"permission-mode\"}\n")
	l := b.delivery("cse_held", "")
	start := time.Now()
	err := l.waitProof(transcriptSizes(b.c.transcriptPaths("cse_held")), "a plain ascii message from agora")
	var ec *confirmationError
	if !errors.As(err, &ec) {
		t.Fatalf("held message: %v", err)
	}
	if elapsed := time.Since(start); elapsed < 120*time.Millisecond || elapsed > 2*time.Second {
		t.Errorf("unconfirmed after %s: want the first window plus the bounded recheck", elapsed)
	}
}

func TestDepositAfterSocketGoneIsSessionEnded(t *testing.T) {
	b := newBench(t)
	l := b.delivery("cse_gone", filepath.Join(t.TempDir(), "gone.sock"))
	l.mode = "bypass"
	err := l.Deliver("a plain ascii message from agora", &contract.DeliveryMessage{ID: "7"})
	if !errors.Is(err, contract.SessionEndedRefusal) {
		t.Fatalf("socket gone: %v (%T), want a session-ended refusal", err, err)
	}
	if !strings.Contains(err.Error(), "session ended") {
		t.Errorf("reason: %q", err)
	}
}

func TestIsSocketGoneOnConnRefused(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "gone.sock")
	if !isSocketGone(missing, "ConnectionRefusedError", syscall.ECONNREFUSED) {
		t.Fatal("missing socket path with ConnectionRefusedError must be treated as gone")
	}
	present := filepath.Join(dir, "live.sock")
	if err := os.WriteFile(present, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if isSocketGone(present, "ConnectionRefusedError", syscall.ECONNREFUSED) {
		t.Fatal("existing socket path with ConnectionRefusedError must not be treated as gone")
	}
	if isSocketGone(`\\.\pipe\missing`, "ConnectionRefusedError", syscall.ECONNREFUSED) {
		t.Fatal("named pipe with ConnectionRefusedError must not stat as a missing file")
	}
}
