package domain

import "testing"

func TestMachineLaunchScopeOf(t *testing.T) {
	approved := MachineProject{Checked: true}
	detected := MachineProject{}
	cases := []struct {
		name      string
		projects  []MachineProject
		tool      bool
		state     string
		launchabl int
		counted   int
	}{
		{"every approved project launches", []MachineProject{approved, approved}, true, MachineLaunchAll, 2, 2},
		{"some approved project launches", []MachineProject{approved, detected}, true, MachineLaunchSome, 1, 2},
		{"no tool accepted, nothing launches", []MachineProject{approved, approved}, false, MachineLaunchNone, 0, 2},
		{"no declared folder, nothing launches", nil, true, MachineLaunchNone, 0, 0},
		{"missing folder is not counted", []MachineProject{approved, {Checked: true, Missing: true}}, true, MachineLaunchAll, 1, 1},
		{"ignored unapproved folder is not counted", []MachineProject{approved, {Ignored: true}}, true, MachineLaunchAll, 1, 1},
		{"ignored approved folder is counted", []MachineProject{{Checked: true, Ignored: true}}, true, MachineLaunchAll, 1, 1},
	}
	for _, tcase := range cases {
		t.Run(tcase.name, func(t *testing.T) {
			state, launchable, counted := MachineLaunchScopeOf(tcase.projects, tcase.tool)
			if state != tcase.state || launchable != tcase.launchabl || counted != tcase.counted {
				t.Fatalf("MachineLaunchScopeOf() = %q %d %d, want %q %d %d", state, launchable, counted, tcase.state, tcase.launchabl, tcase.counted)
			}
		})
	}
}
