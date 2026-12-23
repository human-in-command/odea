package codex

import "testing"

func TestIsSharedService(t *testing.T) {
	c := &Codex{}
	if !c.IsSharedService([]string{"/usr/bin/codex", "app-server", "--listen"}) {
		t.Error("the daemon is the shared service")
	}
	if c.IsSharedService([]string{"codex", "exec"}) || c.IsSharedService([]string{"node", "app-server"}) || c.IsSharedService(nil) {
		t.Error("only the daemon is shared")
	}
}
