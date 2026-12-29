package machine

import (
	"strings"
	"testing"
)

// The line that takes a process out of the connector's group.
func TestOutOfServiceCommand(t *testing.T) {
	c := OutOfServiceCommand("/usr/bin/systemd-run", []string{"/x/claude", "--bg", "-n", "a b"}, "odea-claude-0402dac4-17")
	want := "/usr/bin/systemd-run|--user|--scope|--collect|--quiet|--slice=odea-sessions.slice|--unit=odea-claude-0402dac4-17|--description=odea-claude-0402dac4-17|--|/x/claude|--bg|-n|a b"
	if got := strings.Join(c, "|"); got != want {
		t.Errorf("command: got %s, want %s", got, want)
	}
	withOOM := outOfServiceCommand("/usr/bin/systemd-run", []string{"/x/claude", "--bg"}, "odea-claude-0402dac4-17", true)
	wantOOM := "/usr/bin/systemd-run|--user|--scope|--collect|--quiet|--slice=odea-sessions.slice|-p|ManagedOOMMemoryPressure=kill|--unit=odea-claude-0402dac4-17|--description=odea-claude-0402dac4-17|--|/x/claude|--bg"
	if got := strings.Join(withOOM, "|"); got != wantOOM {
		t.Errorf("command with OOM: got %s, want %s", got, wantOOM)
	}
	if n := UnitName("odea-claude-cse_01/é x"); n != "odea-claude-cse_01---x" {
		t.Errorf("sanitized unit name: %q", n)
	}
	if n := UnitName(strings.Repeat("a", 300)); len(n) != 200 {
		t.Errorf("bounded unit name: %d", len(n))
	}
}
