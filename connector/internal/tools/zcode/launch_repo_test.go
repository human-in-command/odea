package zcode

import (
	"errors"
	"strings"
	"testing"

	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
)

func fakeRepo(d string) string { return d }

func TestLaunchRefusedOutsideGitRepoWhenNotApproved(t *testing.T) {
	z := &ZCode{machine: &simulatedMachine{}, launchedList: map[string]*launchedConversation{}, Journal: func(string) {},
		gitRoot: func(string) string { return "" }}
	folder := machine.RealPath(t.TempDir())
	_, err := z.Launch(contract.Launch{Folder: folder, Instruction: "Accueil", Binary: "/x/zcode"})
	var refusal *contract.Refusal
	if !errors.As(err, &refusal) || !strings.Contains(err.Error(), contract.RefusalRepositoryNotApproved) || !strings.Contains(err.Error(), folder) {
		t.Fatalf("erreur : %v", err)
	}
	if len(z.launchedList) != 0 {
		t.Fatalf("conversation créée : %v", z.launchedList)
	}
}

func tickedProject(string) bool { return true }

func TestLaunchFollowsProjectApproval(t *testing.T) {
	z, _ := outageBench(t)
	for name, checked := range map[string]func(string) bool{
		"no judge": nil,
		"unticked": func(string) bool { return false },
	} {
		z.WireApproval(checked)
		_, err := z.Launch(contract.Launch{Folder: t.TempDir(), Instruction: "Hello", Binary: "/x/zcode"})
		var refusal *contract.Refusal
		if !errors.As(err, &refusal) || !strings.HasPrefix(refusal.Reason, contract.RefusalRepositoryNotApproved) {
			t.Fatalf("%s: %v", name, err)
		}
		if len(z.launchedList) != 0 {
			t.Fatalf("%s: conversation created: %v", name, z.launchedList)
		}
	}
}

func TestLaunchInGitRepoPassesGuard(t *testing.T) {
	z, _ := outageBench(t)
	_, err := z.Launch(contract.Launch{Folder: t.TempDir(), Instruction: "Accueil", Binary: "/x/zcode"})
	var refusal *contract.Refusal
	if err == nil || errors.As(err, &refusal) {
		t.Fatalf("attendu l'échec de la tenue, pas un refus : %v", err)
	}
}
