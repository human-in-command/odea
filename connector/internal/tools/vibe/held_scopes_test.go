package vibe

import (
	"slices"
	"testing"
)

func TestHeldScopes(t *testing.T) {
	a := &Agent{convs: map[string]*conversation{
		"live":  {Scopes: []string{"odea-vibe-1"}, Persisted: &persistedTurn{Scope: "odea-vibe-2", PID: 7}},
		"ended": {Scopes: []string{"odea-vibe-3"}, Terminated: true},
	}}
	names, pids := a.HeldScopes()
	if !slices.Equal(names, []string{"odea-vibe-1", "odea-vibe-2"}) || !slices.Equal(pids, []int{7}) {
		t.Fatalf("held = %v %v", names, pids)
	}
}
