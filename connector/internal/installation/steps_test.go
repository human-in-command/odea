package installation

import (
	"path/filepath"
	"testing"
	"time"

	"odea/connector/internal/connector"
	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/connector/internal/state"
	"odea/connector/internal/testhome"
	"odea/connector/internal/update"
)

type fakeServiceMachine struct {
	contract.Machine
	svc contract.Service
}

func (f fakeServiceMachine) Service() contract.Service { return f.svc }

type fakeService struct {
	contract.Service
	installed bool
}

func (f *fakeService) Install(string, string, bool) (string, error) {
	f.installed = true
	return "service: fake installed", nil
}

func TestSetUpServiceClearsPendingUpdateTrial(t *testing.T) {
	home := t.TempDir()
	testhome.Set(t, home)
	t.Setenv("ODEA_NO_SYSTEMCTL", "1")
	ch := state.Paths{
		Binary:  filepath.Join(home, ".local", "bin", "odea"),
		Backups: filepath.Join(home, ".odea", "backups"),
		Update:  filepath.Join(home, ".odea", "state", "maj.json"),
		Socket:  filepath.Join(home, ".odea", "run", "odea.sock"),
	}
	if err := update.Write(ch.Update, update.State{
		Trial:       "1.4.0",
		Previous:    "1.3.0",
		Since:       time.Now().UTC(),
		RefusedList: []string{"1.2.0"},
	}); err != nil {
		t.Fatalf("write update state: %v", err)
	}
	svc := &fakeService{}
	inst := &installation{
		o: Options{Computer: fakeServiceMachine{Machine: machine.LocalePath(), svc: svc}},
		c: ch,
	}
	var prog Progress
	if err := inst.setUpService(&prog, false); err != nil {
		t.Fatalf("setUpService: %v", err)
	}
	if !svc.installed {
		t.Fatal("expected Service.Install to be called")
	}
	got := update.Read(ch.Update)
	if got.Trial != "" {
		t.Fatalf("expected Trial cleared by setUpService, got %q", got.Trial)
	}
	if len(got.RefusedList) != 1 || got.RefusedList[0] != "1.2.0" {
		t.Fatalf("expected RefusedList preserved, got %+v", got.RefusedList)
	}
}

// Ticking an excluded tool again. The service still says "exclu" as long as
// it has not applied the choices; the check waits. Another reason is already
// the judgement.
func TestChoicesNotYetRead(t *testing.T) {
	excluded := "cursor-ide : lancer non (" + connector.DecisionSentence(connector.IsExcluded) + ") ; terminer non (" + connector.DecisionSentence(connector.IsExcluded) + ")"
	if !choicesNotYetRead([]string{excluded}) {
		t.Fatal("exclu : les choix ne sont pas encore appliqués")
	}
	confirm := "zcode : lancer non (" + connector.DecisionSentence(connector.ToConfirm) + ")"
	if !choicesNotYetRead([]string{confirm}) {
		t.Fatal("à confirmer : le service n'a pas encore relu")
	}
	if choicesNotYetRead([]string{"cursor-ide : lancer non (binaire cursor introuvable)"}) {
		t.Fatal("un binaire absent n'attend pas les choix")
	}
	if choicesNotYetRead([]string{"cursor-ide : lancer oui, terminer oui"}) {
		t.Fatal("déjà vérifié")
	}
	if choicesNotYetRead(nil) {
		t.Fatal("rien à attendre")
	}
}
