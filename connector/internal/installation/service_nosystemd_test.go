package installation

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/connector/internal/state"
	"odea/connector/internal/testhome"
)

// A service manager that is absent: what the Linux service reports without systemctl.
type absentService struct{ contract.Service }

func (absentService) Install(string, string, bool) (string, error) {
	return "", fmt.Errorf("systemctl not found: %w", machine.ErrNoServiceManager)
}

// A container without systemd: the machine is enrolled, the service cannot be declared, and the
// message says so and gives the command that serves the machine by hand.
func TestSetUpServiceWithoutServiceManagerSaysEnrolled(t *testing.T) {
	home := t.TempDir()
	testhome.Set(t, home)
	ch := state.Paths{
		Binary:  filepath.Join(home, ".local", "bin", "odea"),
		Backups: filepath.Join(home, ".odea", "backups"),
		Update:  filepath.Join(home, ".odea", "state", "maj.json"),
		Socket:  filepath.Join(home, ".odea", "run", "odea.sock"),
	}
	inst := &installation{
		o: Options{Computer: fakeServiceMachine{Machine: machine.LocalePath(), svc: absentService{}}},
		c: ch,
	}
	var prog Progress
	err := inst.setUpService(&prog, false)
	if err == nil {
		t.Fatal("setUpService without a service manager: expected an error")
	}
	for _, want := range []string{"enrolled", "odea connector", "~/.odea"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("message lacks %q: %v", want, err)
		}
	}
}

// A failure of another kind keeps its own message.
func TestSetUpServiceOtherFailureKeepsItsMessage(t *testing.T) {
	home := t.TempDir()
	testhome.Set(t, home)
	ch := state.Paths{
		Binary:  filepath.Join(home, ".local", "bin", "odea"),
		Backups: filepath.Join(home, ".odea", "backups"),
		Update:  filepath.Join(home, ".odea", "state", "maj.json"),
		Socket:  filepath.Join(home, ".odea", "run", "odea.sock"),
	}
	inst := &installation{
		o: Options{Computer: fakeServiceMachine{Machine: machine.LocalePath(), svc: failingService{}}},
		c: ch,
	}
	var prog Progress
	err := inst.setUpService(&prog, false)
	if err == nil || strings.Contains(err.Error(), "enrolled") {
		t.Fatalf("another failure must not claim enrollment: %v", err)
	}
}

type failingService struct{ contract.Service }

func (failingService) Install(string, string, bool) (string, error) {
	return "", fmt.Errorf("launchctl: permission denied")
}
