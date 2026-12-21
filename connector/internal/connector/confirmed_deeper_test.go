package connector

import (
	"os"
	"path/filepath"
	"testing"

	"odea/connector/internal/config"
	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
)

func TestRereadDeclaresConfirmedDeeperReposAndPlainFolders(t *testing.T) {
	if machine.Depth != 4 {
		t.Fatalf("machine.Depth = %d, want 4", machine.Depth)
	}
	base := machine.RealPath(t.TempDir())
	root := filepath.Join(base, "roots")
	excludedRoot := filepath.Join(base, "excluded")
	shallowRepo := filepath.Join(root, "app")
	deepRepo := filepath.Join(root, "d1", "d2", "d3", "d4", "deep-repo")
	deepPlain := filepath.Join(root, "d1", "d2", "d3", "d4", "deep-notes")
	excludedRepo := filepath.Join(excludedRoot, "secret")
	missingPath := filepath.Join(root, "d1", "d2", "d3", "d4", "missing")
	for _, p := range []string{
		filepath.Join(shallowRepo, ".git"),
		filepath.Join(deepRepo, ".git"),
		deepPlain,
		filepath.Join(excludedRepo, ".git"),
	} {
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	o := &approvalTool{}
	c := &Connector{
		Conf:          &config.MachineConfig{},
		Machine:       machine.LocalePath(),
		Tools:         []contract.Tool{o},
		Journal:       func(string) {},
		states:        map[string]string{o.Name(): "confirmed"},
		installations: map[string]*contract.Installation{o.Name(): {Binary: "/bin/cursor-agent"}},
		repos:         map[string]repos{},
		choices: Choices{
			"roots":        {root: "confirmed", excludedRoot: "excluded"},
			"repositories": {deepRepo: "confirmed", deepPlain: "confirmed", missingPath: "confirmed", excludedRepo: "confirmed", root: "confirmed", "/": "confirmed", machine.PersonalFolder(): "confirmed"},
		},
		rules: &contract.Rules{
			Roots:    []string{root},
			Excluded: []string{excludedRoot},
			Depth:    machine.Depth,
			Sessions: false,
		},
	}
	o.judge = c.ProjectApproved

	c.Reread(false)

	body := c.DeclarationBody()
	var got []DeclarationRepo
	for _, inst := range body.Installations {
		if inst.Tool == o.Name() {
			got = inst.Repositories
		}
	}
	// Confirmed deeper entries come before depth-scanned root entries; missing,
	// excluded, root conflict, home dir, and "/" are omitted.
	if len(got) != 3 {
		t.Fatalf("expected 3 declared repositories, got %+v", got)
	}
	if got[0].Path != deepPlain || got[0].Source != "confirmed" || got[0].ToApprove {
		t.Errorf("declared[0]: %+v", got[0])
	}
	if got[1].Path != deepRepo || got[1].Source != "confirmed" || got[1].ToApprove {
		t.Errorf("declared[1]: %+v", got[1])
	}
	if got[2].Path != shallowRepo || got[2].Source != "root" {
		t.Errorf("declared[2]: %+v", got[2])
	}

	if ok, known := c.RepositoryAllowed(o.Name(), "deep-repo", deepRepo); !ok || !known {
		t.Errorf("RepositoryAllowed(deep-repo) = %v, %v; want true, true", ok, known)
	}
	if ok, known := c.RepositoryAllowed(o.Name(), "", deepPlain); !ok || !known {
		t.Errorf("RepositoryAllowed(deepPlain) = %v, %v; want true, true", ok, known)
	}
	if gotFolder, ok := c.AllowedFolder(deepRepo); !ok || gotFolder != deepRepo {
		t.Errorf("AllowedFolder(deepRepo) = %q, %v", gotFolder, ok)
	}
	if gotFolder, ok := c.AllowedFolder(deepPlain); !ok || gotFolder != deepPlain {
		t.Errorf("AllowedFolder(deepPlain) = %q, %v", gotFolder, ok)
	}
}
