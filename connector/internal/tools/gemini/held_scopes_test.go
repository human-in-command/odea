package gemini

import (
	"slices"
	"testing"
)

func TestHeldScopes(t *testing.T) {
	a := &Agent{convs: map[string]*conversation{
		"live":  {Scopes: []string{"odea-gemini-1"}, ACPRelay: &persistedACPRelay{SystemdUnit: "odea-gemini-2", PID: 7, EnginePID: 8}},
		"ended": {Scopes: []string{"odea-gemini-3"}, Terminated: true},
	}}
	names, pids := a.HeldScopes()
	if !slices.Equal(names, []string{"odea-gemini-1", "odea-gemini-2"}) || !slices.Equal(pids, []int{7, 8}) {
		t.Fatalf("held = %v %v", names, pids)
	}
}
