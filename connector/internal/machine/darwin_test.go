//go:build darwin

package machine

import (
	"os"
	"slices"
	"strings"
	"testing"
)

func TestDarwinReadsItsOwnProcess(t *testing.T) {
	m := localePath()
	start, err := m.ProcessStart(os.Getpid())
	if err != nil || start == "" {
		t.Fatalf("ProcessStart = %q, %v", start, err)
	}
	if alive, err := m.ProcessAlive(os.Getpid(), start); err != nil || !alive {
		t.Fatalf("ProcessAlive = %v, %v", alive, err)
	}
	if alive, _ := m.ProcessAlive(os.Getpid(), "Thu Jan  1 00:00:00 1970"); alive {
		t.Fatal("alive under another start time")
	}
	if parent, err := m.Parent(os.Getpid()); err != nil || parent != os.Getppid() {
		t.Fatalf("Parent = %d, %v; want %d", parent, err, os.Getppid())
	}
	if argv, err := m.CommandLine(os.Getpid()); err != nil || len(argv) == 0 || !strings.HasSuffix(argv[0], ".test") {
		t.Fatalf("CommandLine = %q, %v; want this test binary", argv, err)
	}
	if !slices.Contains(Descendants(os.Getppid()), os.Getpid()) || Zombie(os.Getpid()) {
		t.Fatal("own process missing from its parent's descendants, or a zombie")
	}
}

func TestLaunchdAgentFindsTheOdeaCommand(t *testing.T) {
	text, err := launchd{}.Text("/Users/alice/.odea/bin/odea")
	if err != nil || !strings.Contains(text, "/.local/bin:") {
		t.Fatalf("Text = %v, %s", err, text)
	}
}
