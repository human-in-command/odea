package delivery

// Claude Code replaces the ODEA_ROLE inherited from its daemon with the role of the spawn, before the declaration.

import (
	"testing"

	"odea/connector/internal/contract"
)

type fakeFixingTool struct {
	*fakeTool
	role string
}

func (o *fakeFixingTool) FixSignal(sig contract.Signal) contract.Signal {
	sig.Role = o.role
	return sig
}

func declaredRole(t *testing.T, j *[][]any) string {
	t.Helper()
	if len(*j) != 1 {
		t.Fatalf("%d déclarations", len(*j))
	}
	body, _ := (*j)[0][2].(map[string]any)
	r, _ := body["role"].(string)
	return r
}

func TestDeclarationFixedRole(t *testing.T) {
	a, j := trialWelcome(t, &fakeFixingTool{fakeTool: &fakeTool{name: "claude-code"}, role: "Lien — retrait"})
	a.Start(startSignal(), 999, true)
	if r := declaredRole(t, j); r != "Lien — retrait" {
		t.Errorf("rôle déclaré : %q", r)
	}
	a, j = trialWelcome(t, &fakeFixingTool{fakeTool: &fakeTool{name: "claude-code"}})
	a.Start(startSignal(), 999, true)
	if r := declaredRole(t, j); r != "" {
		t.Errorf("rôle déclaré : %q", r)
	}
	a, j = trialWelcome(t, &fakeTool{name: "claude-code"})
	a.Start(startSignal(), 999, true)
	if r := declaredRole(t, j); r != "pilote" {
		t.Errorf("rôle déclaré : %q", r)
	}
}
