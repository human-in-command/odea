package domain

import "testing"

func TestMachineLaunchScopeOf(t *testing.T) {
	approved := MachineProject{Checked: true, Approved: true}
	detected := MachineProject{Checked: true}
	cases := []struct {
		name      string
		projects  []MachineProject
		state     string
		launchabl int
		counted   int
	}{
		{"every approved project launches", []MachineProject{approved, approved}, MachineLaunchAll, 2, 2},
		{"some approved project launches", []MachineProject{approved, detected}, MachineLaunchSome, 1, 2},
		{"nothing approved, nothing launches", []MachineProject{detected, detected}, MachineLaunchNone, 0, 2},
		{"no declared folder, nothing launches", nil, MachineLaunchNone, 0, 0},
		{"missing folder is not counted", []MachineProject{approved, {Checked: true, Missing: true, Approved: true}}, MachineLaunchAll, 1, 1},
		{"ignored unapproved folder is not counted", []MachineProject{approved, {Ignored: true}}, MachineLaunchAll, 1, 1},
		{"ignored approved folder is counted", []MachineProject{{Checked: true, Ignored: true, Approved: true}}, MachineLaunchAll, 1, 1},
	}
	for _, tcase := range cases {
		t.Run(tcase.name, func(t *testing.T) {
			state, launchable, counted := MachineLaunchScopeOf(tcase.projects)
			if state != tcase.state || launchable != tcase.launchabl || counted != tcase.counted {
				t.Fatalf("MachineLaunchScopeOf() = %q %d %d, want %q %d %d", state, launchable, counted, tcase.state, tcase.launchabl, tcase.counted)
			}
		})
	}
}

func TestMachineProjectApprovedHoldsDeclaredToApproveUnderTrustedRoot(t *testing.T) {
	insts := []Installation{{
		ID: 1, MachineID: 10, Tool: "claude-code",
		Capabilities: []byte(`{"repositories":[
			{"name":"app-c","path":"/home/dev/trusted/app-c","source":"session","to_approve":true}
		]}`),
	}}
	trusted := []InventoryChoice{
		{MachineID: 10, Kind: "root", Key: "/home/dev/trusted", State: "confirmed"},
		{MachineID: 10, Kind: "trusted_root", Key: "/home/dev/trusted", State: "confirmed"},
	}
	tools := []string{"claude-code"}
	if MachineProjectApproved(tools, insts, "app-c", "/home/dev/trusted/app-c", trusted) {
		t.Fatal("a declared to_approve project under a trusted root must not count as launchable")
	}
	confirmed := append(trusted, InventoryChoice{MachineID: 10, Kind: "repository", Key: "/home/dev/trusted/app-c", State: "confirmed"})
	if !MachineProjectApproved(tools, insts, "app-c", "/home/dev/trusted/app-c", confirmed) {
		t.Fatal("an owner-confirmed project must count as launchable")
	}
	if MachineProjectApproved(nil, insts, "app-c", "/home/dev/trusted/app-c", confirmed) {
		t.Fatal("without a tool that can start a session, nothing is launchable")
	}
}
